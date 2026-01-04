package llm

import (
	"context"
	"fmt"

	"github.com/tmc/langchaingo/llms"
	"github.com/tmc/langchaingo/llms/openai"
)

// Config holds the configuration for creating an LLM client.
type Config struct {
	BaseURL string // Custom API base URL (e.g., for proxies or alternative providers)
	APIKey  string // API key for authentication
	Model   string // Model name (e.g., "gpt-4-vision-preview")
}

// Client wraps a langchaingo LLM model with additional functionality.
type Client struct {
	llm    llms.Model
	config Config
}

// NewClient creates a new LLM client using langchaingo's OpenAI implementation.
// It supports custom BaseURL for compatibility with various OpenAI-compatible APIs.
func NewClient(cfg Config) (*Client, error) {
	opts := []openai.Option{
		openai.WithToken(cfg.APIKey),
		openai.WithModel(cfg.Model),
	}

	// Add custom base URL if provided
	if cfg.BaseURL != "" {
		opts = append(opts, openai.WithBaseURL(cfg.BaseURL))
	}

	baseModel, err := openai.New(opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create OpenAI client: %w", err)
	}

	// Wrap the model (as the llms.Model interface) so we can print detailed request/response logs when needed.
	var llmModel llms.Model = baseModel
	llmModel = NewLoggingModel(llmModel, LoggingMeta{BaseURL: cfg.BaseURL, Model: cfg.Model})

	return &Client{
		llm:    llmModel,
		config: cfg,
	}, nil
}

// GetLLM returns the underlying langchaingo LLM model.
func (c *Client) GetLLM() llms.Model {
	return c.llm
}

// GetConfig returns the client configuration.
func (c *Client) GetConfig() Config {
	return c.config
}

// GenerateContent is a convenience method for generating content from the LLM.
func (c *Client) GenerateContent(ctx context.Context, messages []llms.MessageContent, options ...llms.CallOption) (*llms.ContentResponse, error) {
	return c.llm.GenerateContent(ctx, messages, options...)
}

// Call is a convenience method for calling the LLM with a simple prompt.
func (c *Client) Call(ctx context.Context, prompt string, options ...llms.CallOption) (string, error) {
	return llms.GenerateFromSinglePrompt(ctx, c.llm, prompt, options...)
}
