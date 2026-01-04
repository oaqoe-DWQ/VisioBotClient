package model

import (
	"encoding/json"
)

// MessageBuilder provides helper methods for building conversation messages
// following the AutoGLM format.
type MessageBuilder struct{}

// BuildScreenInfo builds screen info JSON string for the model.
// This provides context about the current screen state.
func BuildScreenInfo(currentApp string, extras map[string]interface{}) string {
	info := map[string]interface{}{
		"current_app": currentApp,
	}

	// Add any extra info
	for k, v := range extras {
		// Skip page_source and screenshot as they are handled separately
		if k == "page_source" || k == "screenshot" {
			continue
		}
		info[k] = v
	}

	data, err := json.Marshal(info)
	if err != nil {
		return `{"current_app": "` + currentApp + `"}`
	}
	return string(data)
}

// BuildUserMessageText builds the text content for a user message.
// isFirst indicates whether this is the first message (includes full instruction)
// or a follow-up message (only screen info).
func BuildUserMessageText(instruction string, screenInfo string, isFirst bool) string {
	if isFirst {
		return instruction + "\n\n" + screenInfo
	}
	return "** Screen Info **\n\n" + screenInfo
}

// BuildActionUserMessageText builds user message text for action execution.
// This is a simplified format that includes only the action description and screen info.
func BuildActionUserMessageText(actionDesc string, screenInfo string) string {
	return actionDesc + "\n\n** Screen Info **\n\n" + screenInfo
}

// RemoveImageFromMessage returns a copy of the message with image data removed.
// This is used to save context space when storing history.
func RemoveImageFromMessage(msg Message) Message {
	return Message{
		Role:    msg.Role,
		Content: msg.Content,
		// Image fields are intentionally not copied
	}
}

// CreateAssistantMessage creates an assistant message with thinking and answer.
// This follows the AutoGLM format: <think>...</think><answer>...</answer>
func CreateAssistantMessage(thinking string, answer string) Message {
	content := ""
	if thinking != "" {
		content = "<think>" + thinking + "</think>"
	}
	if answer != "" {
		content += "<answer>" + answer + "</answer>"
	}
	return Message{
		Role:    "assistant",
		Content: content,
	}
}
