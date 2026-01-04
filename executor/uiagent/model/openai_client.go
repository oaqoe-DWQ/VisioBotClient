package model

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lingcetech/visiobotclient/executor/uiagent"
	"go.uber.org/zap"
)

// OpenAIClient implements model.Client using OpenAI-compatible API
type OpenAIClient struct {
	httpClient *http.Client
}

// NewOpenAIClient creates a new OpenAI-compatible client
func NewOpenAIClient() *OpenAIClient {
	return &OpenAIClient{
		httpClient: &http.Client{
			Timeout: 120 * time.Second, // Longer timeout for vision models
		},
	}
}

// getResponseSchema returns the JSON Schema for structured output
// Following the official format: json_schema with strict mode
func (c *OpenAIClient) getResponseSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"thinking": map[string]interface{}{
				"type":        "string",
				"description": "对为什么选择这个操作的简短推理说明（可选）",
			},
			"meta": map[string]interface{}{
				"type":        "string",
				"enum":        []string{"do", "finish", "skip"},
				"description": "操作类型：do表示执行操作，finish表示完成任务，skip表示跳过步骤",
			},
			"name": map[string]interface{}{
				"type":        "string",
				"description": "操作名称，如Tap、Type、Swipe、Launch、Back、Home、Wait、Long Press、Double Tap、Note、Call_API、Interact、Take_over、Skip、ADBCommand、Done等",
			},
			"args": map[string]interface{}{
				"type":        "object",
				"description": "操作参数，根据不同的操作类型提供相应的参数",
				"properties": map[string]interface{}{
					"package": map[string]interface{}{
						"type":        "string",
						"description": "应用包名，用于Launch操作",
					},
					"selector": map[string]interface{}{
						"type":        "object",
						"description": "元素选择器，用于Tap等操作",
						"properties": map[string]interface{}{
							"type": map[string]interface{}{
								"type":        "string",
								"enum":        []string{"text", "id", "resource-id", "xpath", "description", "content-desc"},
								"description": "选择器类型",
							},
							"value": map[string]interface{}{
								"type":        "string",
								"description": "选择器的值",
							},
						},
						"required":             []string{"type", "value"},
						"additionalProperties": false,
					},
					"bounds": map[string]interface{}{
						"type":        "string",
						"description": "元素边界框，格式为[x1,y1][x2,y2]或[x1,y1,x2,y2]",
					},
					"x": map[string]interface{}{
						"type":        "number",
						"description": "X坐标（0~1的相对比例）",
					},
					"y": map[string]interface{}{
						"type":        "number",
						"description": "Y坐标（0~1的相对比例）",
					},
					"from_x": map[string]interface{}{
						"type":        "number",
						"description": "滑动起始X坐标（0~1的相对比例）",
					},
					"from_y": map[string]interface{}{
						"type":        "number",
						"description": "滑动起始Y坐标（0~1的相对比例）",
					},
					"to_x": map[string]interface{}{
						"type":        "number",
						"description": "滑动结束X坐标（0~1的相对比例）",
					},
					"to_y": map[string]interface{}{
						"type":        "number",
						"description": "滑动结束Y坐标（0~1的相对比例）",
					},
					"text": map[string]interface{}{
						"type":        "string",
						"description": "输入文本，用于Type操作",
					},
					"duration_ms": map[string]interface{}{
						"type":        "integer",
						"description": "等待时间（毫秒），用于Wait操作",
					},
					"command": map[string]interface{}{
						"type":        "string",
						"description": "ADB命令，用于ADBCommand操作",
					},
					"driver_type": map[string]interface{}{
						"type":        "string",
						"description": "驱动类型，默认为adb",
					},
					"message": map[string]interface{}{
						"type":        "string",
						"description": "消息内容，用于finish、skip、Note、Take_over等操作",
					},
					"instruction": map[string]interface{}{
						"type":        "string",
						"description": "指令内容，用于Call_API操作",
					},
					"element": map[string]interface{}{
						"type":        "array",
						"description": "元素坐标[x,y]，用于Tap、Long Press、Double Tap等操作",
						"items": map[string]interface{}{
							"type": "number",
						},
					},
				},
				"additionalProperties": false,
			},
		},
		"required":             []string{"meta", "name", "args"},
		"additionalProperties": false,
	}
}

// Complete sends a chat completion request and returns parsed response
func (c *OpenAIClient) Complete(ctx context.Context, messages []Message, cfg uiagent.ModelConfig) (*Response, error) {
	// Default to NOT using JSON Schema to allow more flexible text output (do()/finish()/skip() format)
	// Only use JSON Schema when explicitly enabled via config
	// This matches AutoGLM's behavior which uses simple text format
	return c.completeWithFormat(ctx, messages, cfg, cfg.SupportFormatOutput)
}

// completeWithFormat sends a request with optional response_format
func (c *OpenAIClient) completeWithFormat(ctx context.Context, messages []Message, cfg uiagent.ModelConfig, useJSONFormat bool) (*Response, error) {
	// Build request body
	reqBody := map[string]interface{}{
		"model":             cfg.Model,
		"messages":          c.buildOpenAIMessages(messages),
		"max_tokens":        3000,
		"temperature":       0.0,
		"top_p":             0.85,  // Nucleus sampling parameter (AutoGLM default)
		"frequency_penalty": 0.2,   // Frequency penalty (AutoGLM default)
		"stream":            false, // Non-streaming by default
	}

	// Add reasoning_effort if specified
	if cfg.ReasoningEffort != "" {
		reqBody["reasoning_effort"] = cfg.ReasoningEffort
	}

	// Only add JSON Schema when explicitly enabled
	// By default, we prefer text format (do()/finish()/skip()) which is more compatible
	// with various LLM providers and matches AutoGLM's behavior
	if useJSONFormat {
		// Try json_schema first (supported by Ark/Volcano Engine and some providers)
		reqBody["response_format"] = map[string]interface{}{
			"type": "json_schema",
			"json_schema": map[string]interface{}{
				"name":   "action_response",
				"schema": c.getResponseSchema(),
				"strict": true,
			},
		}
	}

	// Images are not included in LLM calls

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	// Debug log: print message roles to verify system prompt is included
	for i, msg := range messages {
		zap.L().Debug("LLM request message",
			zap.Int("index", i),
			zap.String("role", msg.Role),
			zap.Int("content_length", len(msg.Content)),
			zap.Bool("has_image", msg.Image != "" || msg.ImageURL != ""),
			zap.Bool("has_page_source", msg.PageSourceURL != ""),
		)
	}

	// Create HTTP request
	url := strings.TrimSuffix(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(bodyBytes)))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	// Send request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		zap.L().Error("failed to send request", zap.Error(err))
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		bodyStr := string(body)
		zap.L().Error("API error", zap.Int("status", resp.StatusCode), zap.String("body", bodyStr))

		// If error is about response_format and we're using it, try fallback options
		if resp.StatusCode == http.StatusBadRequest && useJSONFormat &&
			(strings.Contains(bodyStr, "response_format") || strings.Contains(bodyStr, "json_schema") || strings.Contains(bodyStr, "json_object")) {
			// First try json_object as fallback if json_schema failed
			if strings.Contains(bodyStr, "json_schema") && !strings.Contains(bodyStr, "json_object") {
				zap.L().Warn("API does not support json_schema, trying json_object as fallback",
					zap.String("model", cfg.Model),
					zap.String("base_url", cfg.BaseURL),
				)
				// Retry with json_object format
				return c.completeWithJSONObject(ctx, messages, cfg)
			}
			// If json_object also fails, retry without format
			zap.L().Warn("API does not support response_format, retrying without format",
				zap.String("model", cfg.Model),
				zap.String("base_url", cfg.BaseURL),
			)
			// Retry without response_format
			return c.completeWithFormat(ctx, messages, cfg, false)
		}

		return nil, fmt.Errorf("API error: %d - %s", resp.StatusCode, bodyStr)
	}

	// Parse response
	var apiResp struct {
		Choices []struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if len(apiResp.Choices) == 0 {
		return nil, fmt.Errorf("no choices in response")
	}

	content := apiResp.Choices[0].Message.Content
	// Reject empty or whitespace-only model responses to avoid storing huge blank content
	if strings.TrimSpace(content) == "" {
		return nil, fmt.Errorf("empty content from model")
	}

	// Parse response - prioritize text format (do()/finish()/skip()) as it's more reliable
	// This matches AutoGLM's parsing behavior
	response := &Response{
		Raw: content,
	}

	// First try to extract from <think> and <answer> tags (AutoGLM/phone_agent format)
	// This is the preferred format and should be tried first
	if thinking, answer, ok := extractFromXMLTags(content); ok {
		response.Thinking = thinking
		response.Answer = answer
		return response, nil
	}

	// Try to parse text format with action markers (do()/finish()/skip())
	// This handles cases without XML tags but with function call format
	thinking := ""
	answer := content

	idxDo := strings.Index(content, "do(action=")
	idxFinish := strings.Index(content, "finish(message=")
	idxSkip := strings.Index(content, "skip(message=")

	// Find the earliest action marker
	idx := -1
	if idxDo >= 0 {
		idx = idxDo
	}
	if idxFinish >= 0 && (idx < 0 || idxFinish < idx) {
		idx = idxFinish
	}
	if idxSkip >= 0 && (idx < 0 || idxSkip < idx) {
		idx = idxSkip
	}

	if idx >= 0 {
		thinking = strings.TrimSpace(content[:idx])
		answer = content[idx:]
		if parsedActions, ok := parseDoActions(answer); ok {
			response.Thinking = thinking
			response.Action = &parsedActions[0]
			// Convert to slice of pointers
			var actionPtrs []*uiagent.ParsedAction
			for i := range parsedActions {
				actionPtrs = append(actionPtrs, &parsedActions[i])
			}
			response.Actions = actionPtrs
			response.Answer = answer
			return response, nil
		}
	}

	// Fallback: try to parse as JSON (structured format from JSON Schema)
	if strings.HasPrefix(strings.TrimSpace(content), "{") {
		var rawJSON map[string]interface{}
		if err := json.Unmarshal([]byte(content), &rawJSON); err == nil {
			// Extract thinking
			if t, ok := rawJSON["thinking"].(string); ok {
				response.Thinking = t
			} else if t, ok := rawJSON["thought"].(string); ok {
				response.Thinking = t
			}

			// Parse action from JSON
			var parsedAction uiagent.ParsedAction
			if meta, ok := rawJSON["meta"].(string); ok {
				parsedAction.Meta = strings.ToLower(meta)
			}
			if name, ok := rawJSON["name"].(string); ok {
				parsedAction.Name = name
			}
			if args, ok := rawJSON["args"].(map[string]interface{}); ok {
				parsedAction.Args = args
			}
			parsedAction.Raw = content

			if parsedAction.Name != "" {
				response.Action = &parsedAction
				response.Actions = []*uiagent.ParsedAction{&parsedAction}
				response.Answer = content
				return response, nil
			}
		}
	}

	// If we got here, couldn't parse any action format - return response as-is
	response.Thinking = thinking
	response.Answer = answer

	return response, nil
}

// completeWithJSONObject sends a request with json_object response format as fallback
func (c *OpenAIClient) completeWithJSONObject(ctx context.Context, messages []Message, cfg uiagent.ModelConfig) (*Response, error) {
	// Build request body with json_object format
	reqBody := map[string]interface{}{
		"model":             cfg.Model,
		"messages":          c.buildOpenAIMessages(messages),
		"max_tokens":        3000,
		"temperature":       0.0,
		"top_p":             0.85,
		"frequency_penalty": 0.2,
		"stream":            false,
		"response_format": map[string]interface{}{
			"type": "json_object",
		},
	}

	// Add reasoning_effort if specified
	if cfg.ReasoningEffort != "" {
		reqBody["reasoning_effort"] = cfg.ReasoningEffort
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	// Create HTTP request
	url := strings.TrimSuffix(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(bodyBytes)))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	// Send request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		zap.L().Error("failed to send request", zap.Error(err))
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		bodyStr := string(body)
		zap.L().Error("API error with json_object", zap.Int("status", resp.StatusCode), zap.String("body", bodyStr))
		// If json_object also fails, retry without format
		zap.L().Warn("API does not support json_object, retrying without format",
			zap.String("model", cfg.Model),
			zap.String("base_url", cfg.BaseURL),
		)
		return c.completeWithFormat(ctx, messages, cfg, false)
	}

	// Parse response (same as completeWithFormat)
	var apiResp struct {
		Choices []struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if len(apiResp.Choices) == 0 {
		return nil, fmt.Errorf("no choices in response")
	}

	content := apiResp.Choices[0].Message.Content
	// Reject empty or whitespace-only model responses to avoid storing huge blank content
	if strings.TrimSpace(content) == "" {
		return nil, fmt.Errorf("empty content from model")
	}

	// Parse response - with json_object, the response should be valid JSON
	response := &Response{
		Raw: content,
	}

	// Parse as JSON
	var rawJSON map[string]interface{}
	if err := json.Unmarshal([]byte(content), &rawJSON); err == nil {
		// Extract thinking
		if thinking, ok := rawJSON["thinking"].(string); ok {
			response.Thinking = thinking
		} else if thinking, ok := rawJSON["thought"].(string); ok {
			response.Thinking = thinking
		}

		// Parse action from JSON
		var parsedAction uiagent.ParsedAction
		if meta, ok := rawJSON["meta"].(string); ok {
			parsedAction.Meta = strings.ToLower(meta)
		}
		if name, ok := rawJSON["name"].(string); ok {
			parsedAction.Name = name
		}
		if args, ok := rawJSON["args"].(map[string]interface{}); ok {
			parsedAction.Args = args
		}
		parsedAction.Raw = content

		if parsedAction.Name != "" {
			response.Action = &parsedAction
			response.Actions = []*uiagent.ParsedAction{&parsedAction}
			response.Answer = content
			return response, nil
		}
	}

	// Fallback: try parsing text format
	// First try to extract from <think> and <answer> tags (phone_agent format)
	if thinking, answer, ok := extractFromXMLTags(content); ok {
		response.Thinking = thinking
		response.Answer = answer
		return response, nil
	}

	// Extract thinking and attempt to parse legacy do(...) / finish(...) formats
	thinking := ""
	answer := content

	idxDo := strings.Index(content, "do(action=")
	idxFinish := strings.Index(content, "finish(message=")
	idx := -1
	if idxDo >= 0 {
		idx = idxDo
	} else if idxFinish >= 0 {
		idx = idxFinish
	}

	if idx >= 0 {
		thinking = strings.TrimSpace(content[:idx])
		answer = content[idx:]
		if parsedActions, ok := parseDoActions(answer); ok {
			response.Thinking = thinking
			response.Action = &parsedActions[0]
			// Convert to slice of pointers
			var actionPtrs []*uiagent.ParsedAction
			for i := range parsedActions {
				actionPtrs = append(actionPtrs, &parsedActions[i])
			}
			response.Actions = actionPtrs
			response.Answer = content
			return response, nil
		}
	}

	response.Thinking = thinking
	response.Answer = answer

	return response, nil
}

// CompleteStream sends a streaming request and calls onToken for each token received
func (c *OpenAIClient) CompleteStream(ctx context.Context, messages []Message, cfg uiagent.ModelConfig, onToken func(token string)) (*Response, error) {
	// Build request body with streaming enabled
	reqBody := map[string]interface{}{
		"model":             cfg.Model,
		"messages":          c.buildOpenAIMessages(messages),
		"max_tokens":        3000,
		"temperature":       0.0,
		"top_p":             0.85, // Nucleus sampling parameter (AutoGLM default)
		"frequency_penalty": 0.2,  // Frequency penalty (AutoGLM default)
		"stream":            true, // Enable streaming
	}

	// Add reasoning_effort if specified
	if cfg.ReasoningEffort != "" {
		reqBody["reasoning_effort"] = cfg.ReasoningEffort
	}

	// Add vision support if image is present (and no page source)
	for _, msg := range messages {
		if (msg.Image != "" || msg.ImageURL != "") && msg.PageSourceURL == "" {
			reqBody["max_tokens"] = 4096 // More tokens for vision models
			break
		}
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	// Create HTTP request
	url := strings.TrimSuffix(cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(bodyBytes)))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	// Send request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		zap.L().Error("failed to send streaming request", zap.Error(err))
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		zap.L().Error("API error", zap.Int("status", resp.StatusCode), zap.String("body", string(body)))
		return nil, fmt.Errorf("API error: %d - %s", resp.StatusCode, string(body))
	}

	// Parse streaming response
	// OpenAI streaming format: data: {...}\n\ndata: {...}\n\n...
	var fullContent strings.Builder
	scanner := bufio.NewScanner(resp.Body)

	// Read streaming chunks line by line
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines and non-data lines
		if line == "" || !strings.HasPrefix(line, "data: ") {
			continue
		}

		// Check for [DONE] marker
		jsonData := strings.TrimPrefix(line, "data: ")
		if jsonData == "[DONE]" {
			break
		}

		// Parse JSON chunk
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}

		if err := json.Unmarshal([]byte(jsonData), &chunk); err != nil {
			zap.L().Warn("failed to parse streaming chunk", zap.Error(err), zap.String("chunk", jsonData))
			continue
		}

		// Process each choice
		for _, choice := range chunk.Choices {
			if choice.Delta.Content != "" {
				// Call onToken callback for each token
				if onToken != nil {
					onToken(choice.Delta.Content)
				}
				// Accumulate content
				fullContent.WriteString(choice.Delta.Content)
			}
			// Check if stream is finished
			if choice.FinishReason != "" {
				break
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read stream: %w", err)
	}

	content := fullContent.String()
	// Reject empty or whitespace-only streaming responses to avoid storing huge blank content
	if strings.TrimSpace(content) == "" {
		return nil, fmt.Errorf("empty content from model (stream)")
	}

	// Parse response - with JSON Schema, the response should always be valid JSON
	response := &Response{
		Raw: content,
	}

	// Parse as JSON (structured format from JSON Schema)
	var rawJSON map[string]interface{}
	if err := json.Unmarshal([]byte(content), &rawJSON); err == nil {
		// Extract thinking
		if thinking, ok := rawJSON["thinking"].(string); ok {
			response.Thinking = thinking
		} else if thinking, ok := rawJSON["thought"].(string); ok {
			response.Thinking = thinking
		}

		// Parse action from JSON
		var parsedAction uiagent.ParsedAction
		if meta, ok := rawJSON["meta"].(string); ok {
			parsedAction.Meta = strings.ToLower(meta)
		}
		if name, ok := rawJSON["name"].(string); ok {
			parsedAction.Name = name
		}
		if args, ok := rawJSON["args"].(map[string]interface{}); ok {
			parsedAction.Args = args
		}
		parsedAction.Raw = content

		if parsedAction.Name != "" {
			response.Action = &parsedAction
			response.Actions = []*uiagent.ParsedAction{&parsedAction}
			response.Answer = content
			return response, nil
		}
	}

	// Fallback: if JSON Schema didn't work, try parsing text format
	if strings.HasPrefix(strings.TrimSpace(content), "{") {
		// Try to parse as JSON first (structured format)
		var rawJSON map[string]interface{}
		if err := json.Unmarshal([]byte(content), &rawJSON); err == nil {
			if thinking, ok := rawJSON["thinking"].(string); ok {
				response.Thinking = thinking
			} else if thinking, ok := rawJSON["thought"].(string); ok {
				response.Thinking = thinking
			}
		}

		var parsedAction uiagent.ParsedAction
		if err := json.Unmarshal([]byte(content), &parsedAction); err == nil && parsedAction.Name != "" {
			response.Action = &parsedAction
			response.Actions = []*uiagent.ParsedAction{&parsedAction}
			response.Answer = content
			return response, nil
		}
	}

	// Fallback: parse text format (do(action=...) or finish(message=...))
	// First try to extract from <think> and <answer> tags (phone_agent format)
	if thinking, answer, ok := extractFromXMLTags(content); ok {
		response.Thinking = thinking
		response.Answer = answer
		return response, nil
	}

	// Extract thinking and attempt to parse legacy do(...) / finish(...) formats
	thinking := ""
	answer := content

	idxDo := strings.Index(content, "do(action=")
	idxFinish := strings.Index(content, "finish(message=")
	idx := -1
	if idxDo >= 0 {
		idx = idxDo
	} else if idxFinish >= 0 {
		idx = idxFinish
	}

	if idx >= 0 {
		thinking = strings.TrimSpace(content[:idx])
		answer = content[idx:]
		if parsedActions, ok := parseDoActions(answer); ok {
			response.Thinking = thinking
			response.Action = &parsedActions[0]
			// Convert to slice of pointers
			var actionPtrs []*uiagent.ParsedAction
			for i := range parsedActions {
				actionPtrs = append(actionPtrs, &parsedActions[i])
			}
			response.Actions = actionPtrs
			response.Answer = content
			return response, nil
		}
	}

	response.Thinking = thinking
	response.Answer = answer

	return response, nil
}

// extractFromXMLTags extracts thinking and answer from phone_agent XML format:
// <think>...</think><answer>...</answer> or <think>...</think><answer>...</answer>
func extractFromXMLTags(content string) (thinking, answer string, ok bool) {
	answerRe := regexp.MustCompile(`(?i)<answer>(.*?)</answer>`)
	answerMatches := answerRe.FindStringSubmatch(content)

	if len(answerMatches) < 2 {
		return "", "", false
	}

	answer = strings.TrimSpace(answerMatches[1])

	// Try <think>...</think> format
	thinkRe := regexp.MustCompile(`(?i)<think>(.*?)</think>`)
	thinkMatches := thinkRe.FindStringSubmatch(content)
	if len(thinkMatches) >= 2 {
		return strings.TrimSpace(thinkMatches[1]), answer, true
	}

	// Try <think>...</think> format (phone_agent format)
	reasoningRe := regexp.MustCompile(`(?i)<think>(.*?)</think>`)
	reasoningMatches := reasoningRe.FindStringSubmatch(content)
	if len(reasoningMatches) >= 2 {
		return strings.TrimSpace(reasoningMatches[1]), answer, true
	}

	// If no thinking tag found, return answer only
	return "", answer, true
}

// parseDoActions parses do(...) / finish(...) / skip(...) text formats into ParsedActions.
// Supports patterns like:
//
//	do(action="Launch", app="QQ")
//	do(action="Type", text="hello")
//	do(action="Tap", element=[499,948])
//	do(action="Swipe", start=[500,800], end=[500,200])
//	do(action="Long Press", element=[499,948])
//	do(action="Double Tap", element=[499,948])
//	do(action="Take_over", message="...")
//	do(action="Note", message="...")
//	do(action="Interact", message="...", options=[...])
//	finish(message="...")
//	skip(message="...")
func parseDoActions(content string) ([]uiagent.ParsedAction, bool) {
	var actions []uiagent.ParsedAction
	trim := strings.TrimSpace(content)

	// Regexes - support action names with spaces like "Long Press", "Double Tap"
	doRe := regexp.MustCompile(`(?i)do\s*\(\s*action\s*=\s*["']?([A-Za-z_][A-Za-z0-9_ -]*)["']?\s*(,.*)?\)`)
	finishRe := regexp.MustCompile(`(?i)finish\s*\(\s*message\s*=\s*(?:"(.*?)"|'(.*?)')\s*\)`)
	skipRe := regexp.MustCompile(`(?i)skip\s*\(\s*message\s*=\s*(?:"(.*?)"|'(.*?)')\s*\)`)

	type matchInfo struct {
		start  int
		end    int
		parsed uiagent.ParsedAction
	}
	var matches []matchInfo

	// Find do matches
	doMatches := doRe.FindAllStringSubmatchIndex(trim, -1)
	for _, m := range doMatches {
		pa := uiagent.ParsedAction{
			Meta: "do",
			Name: strings.TrimSpace(trim[m[2]:m[3]]),
			Raw:  trim[m[0]:m[1]],
		}

		rest := ""
		if len(m) >= 6 && m[4] != -1 {
			rest = trim[m[4]:m[5]]
		}

		args := map[string]interface{}{}

		// extract app (for Launch operation)
		appRe := regexp.MustCompile(`(?i)app\s*=\s*(?:"(.*?)"|'(.*?)')`)
		if am := appRe.FindStringSubmatch(rest); len(am) >= 3 {
			if am[1] != "" {
				args["app"] = am[1]
			} else {
				args["app"] = am[2]
			}
		}

		// extract package (for Launch operation)
		pkgRe := regexp.MustCompile(`(?i)package\s*=\s*(?:"(.*?)"|'(.*?)')`)
		if pm := pkgRe.FindStringSubmatch(rest); len(pm) >= 3 {
			if pm[1] != "" {
				args["package"] = pm[1]
			} else {
				args["package"] = pm[2]
			}
		}

		// extract text (for Type operation)
		textRe := regexp.MustCompile(`(?i)text\s*=\s*(?:"(.*?)"|'(.*?)')`)
		if tm := textRe.FindStringSubmatch(rest); len(tm) >= 3 {
			if tm[1] != "" {
				args["text"] = tm[1]
			} else {
				args["text"] = tm[2]
			}
		}

		// extract message
		msgRe := regexp.MustCompile(`(?i)message\s*=\s*(?:"(.*?)"|'(.*?)')`)
		if mm := msgRe.FindStringSubmatch(rest); len(mm) >= 3 {
			if mm[1] != "" {
				args["message"] = mm[1]
			} else {
				args["message"] = mm[2]
			}
		}

		// extract duration (for Wait operation)
		durRe := regexp.MustCompile(`(?i)duration\s*=\s*["']?(.*?)["']?(?:,|\))`)
		if dm := durRe.FindStringSubmatch(rest); len(dm) >= 2 {
			args["duration"] = strings.TrimSpace(dm[1])
		}

		// extract selector
		selRe := regexp.MustCompile(`(?i)selector\s*=\s*(?:"(.*?)"|'(.*?)')`)
		if sm := selRe.FindStringSubmatch(rest); len(sm) >= 3 {
			val := ""
			if sm[1] != "" {
				val = sm[1]
			} else {
				val = sm[2]
			}
			args["selector"] = map[string]interface{}{"type": "unknown", "value": val}
		}

		// extract options (for Interact operation) - e.g., options=["option1","option2"]
		optRe := regexp.MustCompile(`(?i)options\s*=\s*\[([^\]]*)\]`)
		if om := optRe.FindStringSubmatch(rest); len(om) >= 2 {
			optionsStr := om[1]
			// Parse options list
			optionItemRe := regexp.MustCompile(`["']([^"']+)["']`)
			optionMatches := optionItemRe.FindAllStringSubmatch(optionsStr, -1)
			var options []interface{}
			for _, optMatch := range optionMatches {
				if len(optMatch) >= 2 {
					options = append(options, optMatch[1])
				}
			}
			if len(options) > 0 {
				args["options"] = options
			}
		}

		// extract element coords [x,y]
		elemRe := regexp.MustCompile(`(?i)element\s*=\s*\[\s*([0-9]+)\s*,\s*([0-9]+)\s*\]`)
		if em := elemRe.FindStringSubmatch(rest); len(em) >= 3 {
			// convert to numbers
			x, _ := strconv.Atoi(em[1])
			y, _ := strconv.Atoi(em[2])
			args["element"] = []interface{}{x, y}
		}

		// extract start coords [x,y] for Swipe
		startRe := regexp.MustCompile(`(?i)start\s*=\s*\[\s*([0-9]+)\s*,\s*([0-9]+)\s*\]`)
		if sm := startRe.FindStringSubmatch(rest); len(sm) >= 3 {
			start_x, _ := strconv.Atoi(sm[1])
			start_y, _ := strconv.Atoi(sm[2])
			args["start"] = []interface{}{start_x, start_y}
		}

		// extract end coords [x,y] for Swipe
		endRe := regexp.MustCompile(`(?i)end\s*=\s*\[\s*([0-9]+)\s*,\s*([0-9]+)\s*\]`)
		if em := endRe.FindStringSubmatch(rest); len(em) >= 3 {
			end_x, _ := strconv.Atoi(em[1])
			end_y, _ := strconv.Atoi(em[2])
			args["end"] = []interface{}{end_x, end_y}
		}

		// Always set args (even if empty, to avoid nil)
		pa.Args = args

		matches = append(matches, matchInfo{start: m[0], end: m[1], parsed: pa})
	}

	// Find finish matches
	finishMatches := finishRe.FindAllStringSubmatchIndex(trim, -1)
	for _, m := range finishMatches {
		msg := ""
		if m[2] != -1 {
			msg = trim[m[2]:m[3]]
		} else if m[4] != -1 {
			msg = trim[m[4]:m[5]]
		}

		pa := uiagent.ParsedAction{
			Meta: "finish",
			Name: "Done",
			Args: map[string]interface{}{"message": msg},
			Raw:  trim[m[0]:m[1]],
		}
		matches = append(matches, matchInfo{start: m[0], end: m[1], parsed: pa})
	}

	// Find skip matches
	skipMatches := skipRe.FindAllStringSubmatchIndex(trim, -1)
	for _, m := range skipMatches {
		msg := ""
		if m[2] != -1 {
			msg = trim[m[2]:m[3]]
		} else if m[4] != -1 {
			msg = trim[m[4]:m[5]]
		}

		pa := uiagent.ParsedAction{
			Meta: "skip",
			Name: "Skip",
			Args: map[string]interface{}{"message": msg},
			Raw:  trim[m[0]:m[1]],
		}
		matches = append(matches, matchInfo{start: m[0], end: m[1], parsed: pa})
	}

	// Sort matches by start index
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].start < matches[j].start
	})

	for _, m := range matches {
		actions = append(actions, m.parsed)
	}

	zap.L().Debug("parseDoActions parsed actions",
		zap.Int("count", len(actions)),
	)

	return actions, len(actions) > 0
}

// buildOpenAIMessages converts uiagent messages to OpenAI format
func (c *OpenAIClient) buildOpenAIMessages(messages []Message) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(messages))
	for _, msg := range messages {
		openAIMsg := map[string]interface{}{
			"role": msg.Role,
		}

		// Add text content
		textContent := msg.Content

		// Add page source URL to content if available
		if msg.PageSourceURL != "" {
			textContent += fmt.Sprintf("\n\n页面源文件（pagesource.txt）已上传到云存储，可通过以下URL访问：%s\n请优先使用此文件来获取完整的页面元素信息（文本、ID、bounds等）。页面源信息比视觉识别更准确，应作为元素定位的首选来源。", msg.PageSourceURL)
		}

		// Build content array for multi-modal messages
		contentParts := []map[string]interface{}{}

		// Add image if available (prefer URL over base64), regardless of page source availability
		// Align with Open-AutoGLM: Image first, then Text
		if msg.ImageURL != "" {
			// Use URL if available
			contentParts = append(contentParts, map[string]interface{}{
				"type": "image_url",
				"image_url": map[string]string{
					"url": msg.ImageURL,
				},
			})
		} else if msg.Image != "" {
			// Fallback to base64
			contentParts = append(contentParts, map[string]interface{}{
				"type": "image_url",
				"image_url": map[string]string{
					"url": "data:image/png;base64," + msg.Image,
				},
			})
		}

		// Always add text content
		contentParts = append(contentParts, map[string]interface{}{
			"type": "text",
			"text": textContent,
		})

		// Use content parts array for multi-modal messages
		openAIMsg["content"] = contentParts

		result = append(result, openAIMsg)
	}
	return result
}
