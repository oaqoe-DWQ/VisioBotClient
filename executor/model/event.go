package model

import "time"

// EventType represents the type of task event
type EventType string

const (
	EventTypeStepStart  EventType = "step_start"
	EventTypeStepEnd    EventType = "step_end"
	EventTypeAction     EventType = "action"
	EventTypeScreenshot EventType = "screenshot"
	EventTypeLog        EventType = "log"
	EventTypeError      EventType = "error"
	EventTypeTaskStart  EventType = "task_start"
	EventTypeTaskEnd    EventType = "task_end"
	EventTypeConfirm    EventType = "confirm"     // Request user confirmation
	EventTypeTakeover   EventType = "takeover"    // User takes over control
	EventTypeInteract   EventType = "interact"    // Request user interaction (multiple choices)
	EventTypeThinking   EventType = "thinking"    // AI thinking process (streaming)
	EventTypePageSource EventType = "page_source" // Page source XML update
)

// TaskEvent represents an event emitted during task execution
type TaskEvent struct {
	Type      EventType   `json:"type"`
	Timestamp time.Time   `json:"timestamp"`
	TaskID    string      `json:"task_id"`
	Payload   interface{} `json:"payload,omitempty"`
}

// StepStartPayload is the payload for step_start event
type StepStartPayload struct {
	StepIndex   int    `json:"step_index"`
	StepContent string `json:"step_content,omitempty"` // Content/description of the current step
	Action      string `json:"action"`
	Thought     string `json:"thought,omitempty"`
}

// StepEndPayload is the payload for step_end event
type StepEndPayload struct {
	StepIndex  int    `json:"step_index"`
	Success    bool   `json:"success"`
	DurationMs int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

// ActionPayload is the payload for action event
type ActionPayload struct {
	StepIndex  int        `json:"step_index"`
	Action     string     `json:"action"`
	Params     StepParams `json:"params"`
	DriverType string     `json:"driver_type"` // adb/uia2
}

// ScreenshotPayload is the payload for screenshot event
type ScreenshotPayload struct {
	StepIndex   int    `json:"step_index"`
	Path        string `json:"path,omitempty"`
	Base64      string `json:"base64,omitempty"`
	IsSensitive bool   `json:"is_sensitive,omitempty"` // Whether screenshot is from a sensitive screen (FLAG_SECURE)
}

// LogPayload is the payload for log event
type LogPayload struct {
	Level   string `json:"level"` // debug/info/warn/error
	Message string `json:"message"`
}

// ErrorPayload is the payload for error event
type ErrorPayload struct {
	StepIndex int    `json:"step_index,omitempty"`
	Code      string `json:"code,omitempty"`
	Message   string `json:"message"`
}

// ConfirmPayload is the payload for confirm event (request user confirmation)
type ConfirmPayload struct {
	StepIndex int    `json:"step_index"`
	Message   string `json:"message"`
	Action    string `json:"action"`
}

// TakeoverPayload is the payload for takeover event
type TakeoverPayload struct {
	Reason string `json:"reason,omitempty"`
}

// ThinkingPayload is the payload for thinking event (streaming AI thoughts)
type ThinkingPayload struct {
	StepIndex int    `json:"step_index"`
	Content   string `json:"content"`             // Streaming content chunk
	Done      bool   `json:"done"`                // Whether thinking is complete
	FullText  string `json:"full_text,omitempty"` // Full thinking text when done
}

// PageSourcePayload is the payload for page_source event
type PageSourcePayload struct {
	StepIndex  int    `json:"step_index"`
	PageSource string `json:"page_source"` // XML page source
}
