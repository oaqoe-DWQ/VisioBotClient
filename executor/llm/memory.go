package llm

import (
	"context"

	"github.com/tmc/langchaingo/memory"
)

// MemoryType represents the type of conversation memory.
type MemoryType string

const (
	MemoryTypeBuffer  MemoryType = "buffer"  // Full conversation buffer
	MemoryTypeWindow  MemoryType = "window"  // Sliding window of recent messages
	MemoryTypeSummary MemoryType = "summary" // Summarized conversation history
)

// MemoryConfig holds the configuration for conversation memory.
type MemoryConfig struct {
	Type       MemoryType // Type of memory to use
	MaxHistory int        // Maximum number of messages to keep (for window type)
}

// DefaultMemoryConfig returns the default memory configuration.
func DefaultMemoryConfig() MemoryConfig {
	return MemoryConfig{
		Type:       MemoryTypeBuffer,
		MaxHistory: 20,
	}
}

// ConversationMemory wraps langchaingo's memory for conversation management.
type ConversationMemory struct {
	buffer *memory.ConversationBuffer
	config MemoryConfig
}

// NewConversationMemory creates a new conversation memory instance.
func NewConversationMemory(cfg MemoryConfig) *ConversationMemory {
	buf := memory.NewConversationBuffer(
		memory.WithHumanPrefix("User"),
		memory.WithAIPrefix("Assistant"),
	)

	return &ConversationMemory{
		buffer: buf,
		config: cfg,
	}
}

// GetBuffer returns the underlying conversation buffer.
func (m *ConversationMemory) GetBuffer() *memory.ConversationBuffer {
	return m.buffer
}

// LoadMemoryVariables loads the conversation history.
func (m *ConversationMemory) LoadMemoryVariables(ctx context.Context) (map[string]interface{}, error) {
	return m.buffer.LoadMemoryVariables(ctx, nil)
}

// SaveContext saves a human-AI interaction to memory.
func (m *ConversationMemory) SaveContext(ctx context.Context, humanInput, aiOutput string) error {
	return m.buffer.SaveContext(ctx,
		map[string]interface{}{"input": humanInput},
		map[string]interface{}{"output": aiOutput},
	)
}

// Clear clears all conversation history.
func (m *ConversationMemory) Clear(ctx context.Context) error {
	return m.buffer.Clear(ctx)
}

// GetChatHistory returns the chat history as a formatted string.
func (m *ConversationMemory) GetChatHistory(ctx context.Context) (string, error) {
	vars, err := m.buffer.LoadMemoryVariables(ctx, nil)
	if err != nil {
		return "", err
	}

	if history, ok := vars["history"].(string); ok {
		return history, nil
	}

	return "", nil
}
