package ai

import (
	"sync"
)

// ConversationContext manages conversation history for multi-turn interactions
type ConversationContext struct {
	mu       sync.RWMutex
	messages []Message
	maxTurns int // Maximum number of turns to keep (0 = unlimited)
}

// NewConversationContext creates a new conversation context
func NewConversationContext(maxTurns int) *ConversationContext {
	return &ConversationContext{
		messages: make([]Message, 0),
		maxTurns: maxTurns,
	}
}

// AddMessage adds a message to the context
func (c *ConversationContext) AddMessage(msg Message) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.messages = append(c.messages, msg)

	// Trim old messages if maxTurns is set
	if c.maxTurns > 0 {
		// Each turn = 1 user + 1 assistant message, so keep 2*maxTurns messages
		maxMessages := c.maxTurns * 2
		if len(c.messages) > maxMessages {
			c.messages = c.messages[len(c.messages)-maxMessages:]
		}
	}
}

// AddUserMessage adds a user message with text content
func (c *ConversationContext) AddUserMessage(text string) {
	c.AddMessage(Message{
		Role: "user",
		Content: []ContentPart{{
			Type: "text",
			Text: text,
		}},
	})
}

// AddUserMessageWithImage adds a user message with text and image
func (c *ConversationContext) AddUserMessageWithImage(text, imageBase64 string) {
	content := []ContentPart{{
		Type: "text",
		Text: text,
	}}

	if imageBase64 != "" {
		content = append(content, ContentPart{
			Type: "image_url",
			ImageURL: &ImageURL{
				URL:    "data:image/png;base64," + imageBase64,
				Detail: "high",
			},
		})
	}

	c.AddMessage(Message{
		Role:    "user",
		Content: content,
	})
}

// AddAssistantMessage adds an assistant message
func (c *ConversationContext) AddAssistantMessage(text string) {
	c.AddMessage(Message{
		Role: "assistant",
		Content: []ContentPart{{
			Type: "text",
			Text: text,
		}},
	})
}

// GetMessages returns a copy of all messages
func (c *ConversationContext) GetMessages() []Message {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make([]Message, len(c.messages))
	copy(result, c.messages)
	return result
}

// RemoveImages creates a copy of messages with images removed (for token efficiency)
func (c *ConversationContext) RemoveImages() []Message {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make([]Message, len(c.messages))
	for i, msg := range c.messages {
		newContent := make([]ContentPart, 0, len(msg.Content))
		for _, part := range msg.Content {
			if part.Type == "text" {
				newContent = append(newContent, part)
			} else if part.Type == "image_url" {
				// Replace image with placeholder text
				newContent = append(newContent, ContentPart{
					Type: "text",
					Text: "[Screenshot]",
				})
			}
		}
		result[i] = Message{
			Role:    msg.Role,
			Content: newContent,
		}
	}
	return result
}

// Clear removes all messages from the context
func (c *ConversationContext) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.messages = make([]Message, 0)
}

// Len returns the number of messages
func (c *ConversationContext) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.messages)
}

// GetLastAssistantMessage returns the last assistant message text
func (c *ConversationContext) GetLastAssistantMessage() string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	for i := len(c.messages) - 1; i >= 0; i-- {
		if c.messages[i].Role == "assistant" {
			for _, part := range c.messages[i].Content {
				if part.Type == "text" {
					return part.Text
				}
			}
		}
	}
	return ""
}
