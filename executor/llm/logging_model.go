package llm

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/tmc/langchaingo/llms"
	"go.uber.org/zap"
)

type LoggingMeta struct {
	BaseURL string
	Model   string
}

// loggingModel wraps a llms.Model and prints every request/response.
//
// Set env var LLM_LOG_FULL=true to print the full request/response payloads.
// (This can be very verbose and may include sensitive screen/page content.)
type loggingModel struct {
	inner llms.Model
	meta  LoggingMeta
}

var llmCallSeq uint64

func NewLoggingModel(inner llms.Model, meta LoggingMeta) llms.Model {
	if inner == nil {
		return nil
	}
	return &loggingModel{inner: inner, meta: meta}
}

func llmLogFullEnabled() bool {
	// If explicitly set, respect it.
	v := strings.TrimSpace(strings.ToLower(os.Getenv("LLM_LOG_FULL")))
	if v != "" {
		switch v {
		case "1", "true", "yes", "y", "on":
			return true
		default:
			return false
		}
	}
	// Default: if zap debug is enabled, log full payloads.
	return zap.L().Core().Enabled(zap.DebugLevel)
}

func (m *loggingModel) GenerateContent(ctx context.Context, messages []llms.MessageContent, options ...llms.CallOption) (*llms.ContentResponse, error) {
	callID := atomic.AddUint64(&llmCallSeq, 1)
	start := time.Now()

	zap.L().Info("LLM call started",
		zap.Uint64("llm_call_id", callID),
		zap.String("model", m.meta.Model),
		zap.String("base_url", m.meta.BaseURL),
		zap.Int("messages_len", len(messages)),
	)

	if llmLogFullEnabled() {
		callOpts := &llms.CallOptions{}
		for _, opt := range options {
			opt(callOpts)
		}

		req := map[string]any{
			"messages": messages,
			"options":  callOpts,
		}
		if b, err := json.MarshalIndent(req, "", "  "); err == nil {
			zap.L().Info("LLM request",
				zap.Uint64("llm_call_id", callID),
				zap.String("request", string(b)),
			)
		} else {
			zap.L().Warn("LLM request marshal failed",
				zap.Uint64("llm_call_id", callID),
				zap.Error(err),
			)
		}
	}

	resp, err := m.inner.GenerateContent(ctx, messages, options...)
	duration := time.Since(start)

	if err != nil {
		// Log error + response if we got one.
		if llmLogFullEnabled() && resp != nil {
			if b, mErr := json.MarshalIndent(resp, "", "  "); mErr == nil {
				zap.L().Error("LLM call failed",
					zap.Uint64("llm_call_id", callID),
					zap.Duration("duration", duration),
					zap.String("response", string(b)),
					zap.Error(err),
				)
			} else {
				zap.L().Error("LLM call failed",
					zap.Uint64("llm_call_id", callID),
					zap.Duration("duration", duration),
					zap.Error(err),
				)
			}
		} else {
			zap.L().Error("LLM call failed",
				zap.Uint64("llm_call_id", callID),
				zap.Duration("duration", duration),
				zap.Error(err),
			)
		}
		return resp, err
	}

	if llmLogFullEnabled() {
		if b, mErr := json.MarshalIndent(resp, "", "  "); mErr == nil {
			zap.L().Info("LLM response",
				zap.Uint64("llm_call_id", callID),
				zap.Duration("duration", duration),
				zap.String("response", string(b)),
			)
		} else {
			zap.L().Warn("LLM response marshal failed",
				zap.Uint64("llm_call_id", callID),
				zap.Duration("duration", duration),
				zap.Error(mErr),
			)
		}
	} else {
		choices := 0
		firstLen := 0
		if resp != nil {
			choices = len(resp.Choices)
			if choices > 0 && resp.Choices[0] != nil {
				firstLen = len(resp.Choices[0].Content)
			}
		}
		zap.L().Info("LLM call finished",
			zap.Uint64("llm_call_id", callID),
			zap.Duration("duration", duration),
			zap.Int("choices", choices),
			zap.Int("first_choice_len", firstLen),
		)
	}

	return resp, nil
}

func (m *loggingModel) Call(ctx context.Context, prompt string, options ...llms.CallOption) (string, error) {
	callID := atomic.AddUint64(&llmCallSeq, 1)
	start := time.Now()

	zap.L().Info("LLM call started (Call)",
		zap.Uint64("llm_call_id", callID),
		zap.String("model", m.meta.Model),
		zap.String("base_url", m.meta.BaseURL),
		zap.Int("prompt_len", len(prompt)),
	)

	if llmLogFullEnabled() {
		callOpts := &llms.CallOptions{}
		for _, opt := range options {
			opt(callOpts)
		}

		req := map[string]any{
			"prompt":  prompt,
			"options": callOpts,
		}
		if b, err := json.MarshalIndent(req, "", "  "); err == nil {
			zap.L().Info("LLM request (Call)",
				zap.Uint64("llm_call_id", callID),
				zap.String("request", string(b)),
			)
		} else {
			zap.L().Warn("LLM request marshal failed (Call)",
				zap.Uint64("llm_call_id", callID),
				zap.Error(err),
			)
		}
	}

	resp, err := m.inner.Call(ctx, prompt, options...)
	duration := time.Since(start)
	if err != nil {
		zap.L().Error("LLM call failed (Call)",
			zap.Uint64("llm_call_id", callID),
			zap.Duration("duration", duration),
			zap.Error(err),
		)
		return resp, err
	}

	if llmLogFullEnabled() {
		zap.L().Info("LLM response (Call)",
			zap.Uint64("llm_call_id", callID),
			zap.Duration("duration", duration),
			zap.String("response", resp),
		)
	} else {
		zap.L().Info("LLM call finished (Call)",
			zap.Uint64("llm_call_id", callID),
			zap.Duration("duration", duration),
			zap.Int("response_len", len(resp)),
		)
	}

	return resp, nil
}
