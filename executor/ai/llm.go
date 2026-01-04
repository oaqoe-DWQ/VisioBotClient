package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/rs/zerolog/log"
	"go.uber.org/zap"
)

// LLMClient is a client for OpenAI-compatible LLM APIs
type LLMClient struct {
	BaseURL    string
	APIKey     string
	Model      string
	HTTPClient *http.Client
}

// NewLLMClient creates a new LLM client
func NewLLMClient(baseURL, apiKey, model string) *LLMClient {
	return &LLMClient{
		BaseURL: baseURL,
		APIKey:  apiKey,
		Model:   model,
		HTTPClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// Message represents a chat message
type Message struct {
	Role    string        `json:"role"`
	Content []ContentPart `json:"content,omitempty"`
}

// UnmarshalJSON supports both string content and structured content parts
// returned by OpenAI/Ark compatible APIs.
func (m *Message) UnmarshalJSON(data []byte) error {
	type alias struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	m.Role = a.Role

	if len(a.Content) == 0 || string(a.Content) == "null" {
		return nil
	}

	// If content is a JSON string
	if len(a.Content) > 0 && a.Content[0] == '"' {
		var text string
		if err := json.Unmarshal(a.Content, &text); err != nil {
			return err
		}
		m.Content = []ContentPart{{Type: "text", Text: text}}
		return nil
	}

	// Otherwise, try to parse as array of content parts
	var parts []ContentPart
	if err := json.Unmarshal(a.Content, &parts); err != nil {
		return err
	}
	m.Content = parts
	return nil
}

// ContentPart represents a content part (text or image)
type ContentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *ImageURL `json:"image_url,omitempty"`
}

// ImageURL represents an image URL
type ImageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

// ThinkingConfig represents thinking mode configuration
type ThinkingConfig struct {
	Type string `json:"type"` // "enabled", "disabled", etc.
}

// ResponseFormat represents response format configuration
type ResponseFormat struct {
	Type string `json:"type"` // "json_object", "json_schema", etc.
}

// ChatRequest represents a chat completion request
type ChatRequest struct {
	Model          string          `json:"model"`
	Messages       []Message       `json:"messages"`
	MaxTokens      int             `json:"max_tokens,omitempty"`
	Temperature    float64         `json:"temperature,omitempty"`
	Stream         bool            `json:"stream,omitempty"`
	Thinking       *ThinkingConfig `json:"thinking,omitempty"`
	ResponseFormat *ResponseFormat `json:"response_format,omitempty"`
}

// ChatResponse represents a chat completion response
type ChatResponse struct {
	ID      string   `json:"id"`
	Choices []Choice `json:"choices"`
	Usage   Usage    `json:"usage"`
}

// Choice represents a completion choice
type Choice struct {
	Index        int     `json:"index"`
	Message      Message `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

// Usage represents token usage
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ActionResponse represents the parsed action from LLM
type ActionResponse struct {
	Thought    string                 `json:"thought"`
	Action     string                 `json:"action"`
	Parameters map[string]interface{} `json:"parameters,omitempty"`
	Done       bool                   `json:"done"`
}

// StreamChunk represents a chunk from streaming response
type StreamChunk struct {
	Content      string `json:"content"`       // Text content chunk
	Done         bool   `json:"done"`          // Whether stream is complete
	FinishReason string `json:"finish_reason"` // Reason for completion
}

// StreamDelta represents the delta in a streaming response
type StreamDelta struct {
	Content string `json:"content,omitempty"`
}

// StreamChoice represents a choice in streaming response
type StreamChoice struct {
	Index        int         `json:"index"`
	Delta        StreamDelta `json:"delta"`
	FinishReason string      `json:"finish_reason,omitempty"`
}

// StreamResponse represents a streaming response chunk
type StreamResponse struct {
	ID      string         `json:"id"`
	Choices []StreamChoice `json:"choices"`
}

// ChatMetrics contains performance metrics for a chat request
type ChatMetrics struct {
	TimeToFirstToken  time.Duration `json:"time_to_first_token"`
	TimeToThinkingEnd time.Duration `json:"time_to_thinking_end,omitempty"`
	TotalTime         time.Duration `json:"total_time"`
	TokensGenerated   int           `json:"tokens_generated,omitempty"`
}

// Chat sends a chat completion request
func (c *LLMClient) Chat(ctx context.Context, messages []Message) (*ChatResponse, error) {
	req := ChatRequest{
		Model:       c.Model,
		Messages:    messages,
		MaxTokens:   4096,
		Temperature: 0.7,
		Stream:      false,
	}

	body, err := json.Marshal(req)
	if err != nil {
		log.Error().Err(err).Msg("failed to marshal chat request")
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := buildChatURL(c.BaseURL)

	logDebug("sending chat completion request",
		zap.String("base_url", c.BaseURL),
		zap.String("url", url),
		zap.String("model", c.Model),
		zap.Int("message_count", len(messages)),
	)

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("failed to create HTTP request")
		logError("failed to create HTTP request", err, zap.String("url", url))
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)

	logDebug("executing HTTP request",
		zap.String("method", httpReq.Method),
		zap.String("url", url),
		zap.String("api_key", maskAPIKey(c.APIKey)),
	)

	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		log.Error().
			Err(err).
			Str("url", url).
			Str("model", c.Model).
			Msg("failed to send HTTP request")
		logError("failed to send HTTP request", err,
			zap.String("url", url),
			zap.String("model", c.Model),
		)
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	logDebug("received HTTP response",
		zap.Int("status_code", resp.StatusCode),
		zap.String("status", resp.Status),
		zap.String("url", url),
	)

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("failed to read response body")
		logError("failed to read response body", err, zap.String("url", url))
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	logDebug("chat response body",
		zap.String("raw_body", truncateString(string(respBytes), 2048)),
		zap.String("escaped_body", truncateString(escapeForLog(string(respBytes)), 2048)),
	)

	if resp.StatusCode != http.StatusOK {
		log.Error().
			Int("status_code", resp.StatusCode).
			Str("status", resp.Status).
			Str("url", url).
			Str("response_body", truncateString(string(respBytes), 2048)).
			Str("model", c.Model).
			Msg("API returned error status")
		logError("API returned error status", fmt.Errorf("API error"),
			zap.Int("status_code", resp.StatusCode),
			zap.String("status", resp.Status),
			zap.String("url", url),
			zap.String("response_body", truncateString(string(respBytes), 2048)),
			zap.String("model", c.Model),
		)
		return nil, fmt.Errorf("API error: %s - %s", resp.Status, string(respBytes))
	}

	var chatResp ChatResponse
	if err := json.NewDecoder(bytes.NewReader(respBytes)).Decode(&chatResp); err != nil {
		log.Error().Err(err).Str("url", url).Msg("failed to decode chat response")
		logError("failed to decode chat response", err,
			zap.String("url", url),
			zap.String("raw_body", truncateString(string(respBytes), 1024)),
		)
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	logDebug("chat completion successful",
		zap.String("model", c.Model),
		zap.Int("choices_count", len(chatResp.Choices)),
		zap.Int("prompt_tokens", chatResp.Usage.PromptTokens),
		zap.Int("completion_tokens", chatResp.Usage.CompletionTokens),
	)

	return &chatResp, nil
}

// ChatStream sends a streaming chat completion request
// Returns a channel that emits StreamChunk for each chunk received
func (c *LLMClient) ChatStream(ctx context.Context, messages []Message, onChunk func(chunk StreamChunk)) (string, *ChatMetrics, error) {
	req := ChatRequest{
		Model:       c.Model,
		Messages:    messages,
		MaxTokens:   4096,
		Temperature: 0.7,
		Stream:      true,
	}

	body, err := json.Marshal(req)
	if err != nil {
		log.Error().Err(err).Msg("failed to marshal streaming chat request")
		return "", nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := buildChatURL(c.BaseURL)
	logDebug("sending streaming chat completion request",
		zap.String("base_url", c.BaseURL),
		zap.String("url", url),
		zap.String("model", c.Model),
		zap.Int("message_count", len(messages)),
	)

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		log.Error().Err(err).Str("url", url).Msg("failed to create streaming HTTP request")
		return "", nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	httpReq.Header.Set("Accept", "text/event-stream")

	logDebug("executing streaming HTTP request",
		zap.String("method", httpReq.Method),
		zap.String("url", url),
		zap.String("api_key", maskAPIKey(c.APIKey)),
	)

	startTime := time.Now()
	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		log.Error().
			Err(err).
			Str("url", url).
			Str("model", c.Model).
			Msg("failed to send streaming HTTP request")
		return "", nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	logDebug("received streaming HTTP response",
		zap.Int("status_code", resp.StatusCode),
		zap.String("status", resp.Status),
		zap.String("url", url),
	)

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		errorBody := string(bodyBytes)
		log.Error().
			Int("status_code", resp.StatusCode).
			Str("status", resp.Status).
			Str("url", url).
			Str("response_body", errorBody).
			Str("model", c.Model).
			Msg("API returned error status for streaming request")
		logError("API returned error status for streaming request", fmt.Errorf("API error"),
			zap.Int("status_code", resp.StatusCode),
			zap.String("status", resp.Status),
			zap.String("url", url),
			zap.String("response_body", errorBody),
			zap.String("model", c.Model),
		)
		return "", nil, fmt.Errorf("API error: %s - %s", resp.Status, errorBody)
	}

	metrics := &ChatMetrics{}
	var fullContent strings.Builder
	firstTokenReceived := false

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}

		// Log raw and escaped line for debugging
		logDebug("stream line",
			zap.String("raw_line", truncateString(line, 1024)),
			zap.String("escaped_line", truncateString(escapeForLog(line), 1024)),
		)

		// Parse SSE data
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")

		// Check for stream end
		if data == "[DONE]" {
			metrics.TotalTime = time.Since(startTime)
			if onChunk != nil {
				onChunk(StreamChunk{Done: true})
			}
			break
		}

		// Parse JSON chunk
		var streamResp StreamResponse
		if err := json.Unmarshal([]byte(data), &streamResp); err != nil {
			log.Warn().Err(err).Str("data", data).Msg("failed to parse stream chunk")
			continue
		}

		// Process choices
		for _, choice := range streamResp.Choices {
			if choice.Delta.Content != "" {
				// Record time to first token
				if !firstTokenReceived {
					metrics.TimeToFirstToken = time.Since(startTime)
					firstTokenReceived = true
				}

				fullContent.WriteString(choice.Delta.Content)
				metrics.TokensGenerated++

				if onChunk != nil {
					onChunk(StreamChunk{
						Content:      choice.Delta.Content,
						FinishReason: choice.FinishReason,
					})
				}
			}

			if choice.FinishReason != "" {
				metrics.TotalTime = time.Since(startTime)
				if onChunk != nil {
					onChunk(StreamChunk{
						Done:         true,
						FinishReason: choice.FinishReason,
					})
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return fullContent.String(), metrics, fmt.Errorf("error reading stream: %w", err)
	}

	return fullContent.String(), metrics, nil
}

// PlanAction sends screenshot and prompt to LLM and gets next action
func (c *LLMClient) PlanAction(ctx context.Context, prompt string, screenshotBase64 string, history []Message) (*ActionResponse, error) {
	// Build messages with vision capability
	messages := make([]Message, 0, len(history)+1)

	// Add system message
	messages = append(messages, Message{
		Role: "system",
		Content: []ContentPart{{
			Type: "text",
			Text: `You are an AI assistant that helps automate UI interactions on mobile devices.
Analyze the screenshot and determine the next action to accomplish the user's goal.

Respond in JSON format:
{
  "thought": "Your reasoning about what you see and what to do next",
  "action": "tap|swipe|input|back|home|wait|done",
  "parameters": {
    "x": 0.5,
    "y": 0.5,
    "text": "input text",
    "from_x": 0.5,
    "from_y": 0.8,
    "to_x": 0.5,
    "to_y": 0.2,
    "duration": 1000
  },
  "done": false
}

Actions:
- tap: tap at coordinates (x, y as 0-1 ratio)
- swipe: swipe from (from_x, from_y) to (to_x, to_y)
- input: type text
- back: press back button
- home: press home button  
- wait: wait for specified duration (ms)
- done: task is complete

Set "done": true when the task goal has been achieved.`,
		}},
	})

	// Add history
	messages = append(messages, history...)

	// Add current turn with screenshot
	userContent := []ContentPart{
		{Type: "text", Text: fmt.Sprintf("User goal: %s\n\nAnalyze the current screen and determine the next action:", prompt)},
	}

	if screenshotBase64 != "" {
		userContent = append(userContent, ContentPart{
			Type: "image_url",
			ImageURL: &ImageURL{
				URL:    "data:image/png;base64," + screenshotBase64,
				Detail: "high",
			},
		})
	}

	messages = append(messages, Message{
		Role:    "user",
		Content: userContent,
	})

	// Call LLM
	resp, err := c.Chat(ctx, messages)
	if err != nil {
		return nil, err
	}

	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("no choices in response")
	}

	// Parse response
	responseText := ""
	for _, part := range resp.Choices[0].Message.Content {
		if part.Type == "text" {
			responseText = part.Text
			break
		}
	}

	// Try to parse JSON from response
	var action ActionResponse
	if err := json.Unmarshal([]byte(responseText), &action); err != nil {
		// Try to extract JSON from markdown code block
		action, err = extractJSONFromResponse(responseText)
		if err != nil {
			log.Warn().Str("response", responseText).Msg("failed to parse LLM response as JSON")
			return &ActionResponse{
				Thought: responseText,
				Action:  "wait",
				Done:    false,
			}, nil
		}
	}

	return &action, nil
}

// extractJSONFromResponse tries to extract JSON from a response that might be wrapped in markdown
func extractJSONFromResponse(response string) (ActionResponse, error) {
	var action ActionResponse

	// Try to find JSON in code blocks
	start := -1
	end := -1

	// Look for ```json or ``` followed by {
	patterns := []string{"```json\n", "```\n{", "```{"}
	for _, pattern := range patterns {
		idx := bytes.Index([]byte(response), []byte(pattern))
		if idx != -1 {
			if pattern == "```json\n" {
				start = idx + len(pattern)
			} else {
				start = idx + 4 // len("```\n") or len("```{")
				if pattern == "```{" {
					start = idx + 3
				}
			}
			break
		}
	}

	if start == -1 {
		// Try to find raw JSON
		for i, c := range response {
			if c == '{' {
				start = i
				break
			}
		}
	}

	if start == -1 {
		return action, fmt.Errorf("no JSON found in response")
	}

	// Find the closing brace
	depth := 0
	for i := start; i < len(response); i++ {
		if response[i] == '{' {
			depth++
		} else if response[i] == '}' {
			depth--
			if depth == 0 {
				end = i + 1
				break
			}
		}
	}

	if end == -1 {
		return action, fmt.Errorf("incomplete JSON in response")
	}

	jsonStr := response[start:end]
	if err := json.Unmarshal([]byte(jsonStr), &action); err != nil {
		return action, fmt.Errorf("failed to parse JSON: %w", err)
	}

	return action, nil
}

// ImageToBase64 converts image bytes to base64 string
func ImageToBase64(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

// buildChatURL ensures the chat completions endpoint is correct for the provided base URL.
// If baseURL already ends with "/chat/completions", it is returned as-is; otherwise the suffix is appended.
func buildChatURL(baseURL string) string {
	trimmed := strings.TrimRight(baseURL, "/")
	if strings.HasSuffix(trimmed, "/chat/completions") {
		return trimmed
	}
	return trimmed + "/chat/completions"
}

// maskAPIKey masks the API key for logging (shows only first 7 and last 4 characters)
func maskAPIKey(key string) string {
	if len(key) <= 11 {
		return "***"
	}
	return key[:7] + "..." + key[len(key)-4:]
}

// escapeForLog escapes a string for safe log output using JSON string rules.
func escapeForLog(s string) string {
	escaped, err := json.Marshal(s)
	if err != nil {
		return s
	}
	// json.Marshal adds quotes; strip them for compactness
	if len(escaped) >= 2 && escaped[0] == '"' && escaped[len(escaped)-1] == '"' {
		return string(escaped[1 : len(escaped)-1])
	}
	return string(escaped)
}

// truncateString truncates a string to maxLen with ellipsis.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

// logDebug logs to zerolog and zap (if available).
func logDebug(msg string, fields ...zap.Field) {
	log.Debug().Msg(msg)
	if global.Log != nil {
		global.Log.Debug(msg, fields...)
	}
}

// logError logs errors to zerolog and zap (if available).
func logError(msg string, err error, fields ...zap.Field) {
	log.Error().Err(err).Msg(msg)
	if global.Log != nil {
		global.Log.Error(msg, append(fields, zap.Error(err))...)
	}
}

// DefaultClient is a global LLM client instance
var DefaultClient *LLMClient

// InitDefaultClient initializes the default LLM client
func InitDefaultClient(baseURL, apiKey, model string) {
	DefaultClient = NewLLMClient(baseURL, apiKey, model)
	log.Debug().
		Str("base_url", baseURL).
		Str("model", model).
		Str("api_key", maskAPIKey(apiKey)).
		Msg("initialized default LLM client")
}
