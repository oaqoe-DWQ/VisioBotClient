package model

import (
	"context"

	"github.com/lingcetech/visiobotclient/executor/uiagent"
)

// Message mirrors basic chat message format for LLM requests.
type Message struct {
	Role          string
	Content       string
	Image         string // base64 image if multi-modal is enabled (fallback if ImageURL is empty)
	ImageURL      string // URL to image if uploaded to cloud storage
	PageSourceURL string // URL to page source file if uploaded to cloud storage
}

// Response contains LLM outputs parsed for agent consumption.
type Response struct {
	Thinking string
	Answer   string
	Raw      string
	Action   *uiagent.ParsedAction
	Actions  []*uiagent.ParsedAction
}

// Client is an abstraction over the underlying LLM provider (OpenAI/Ark/etc.).
type Client interface {
	Complete(ctx context.Context, messages []Message, cfg uiagent.ModelConfig) (*Response, error)
	CompleteStream(ctx context.Context, messages []Message, cfg uiagent.ModelConfig, onToken func(token string)) (*Response, error)
}
