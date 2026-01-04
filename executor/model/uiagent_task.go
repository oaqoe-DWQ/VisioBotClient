package model

import (
	"time"

	"gorm.io/gorm"
)

// UIAgentTask represents a UI agent task execution
type UIAgentTask struct {
	gorm.Model
	TaskID      string     `gorm:"index;size:255" json:"task_id"`    // Unique task ID
	UserPrompt  string     `gorm:"type:text" json:"user_prompt"`     // Original user prompt
	DeviceID    string     `gorm:"index;size:255" json:"device_id"`  // Target device serial
	PackageName string     `gorm:"size:255" json:"package_name"`     // Target app package name
	ModelID     uint       `gorm:"index" json:"model_id"`            // LLM model ID
	Status      string     `gorm:"size:50" json:"status"`            // running, completed, failed, stopped
	MaxSteps    int        `json:"max_steps"`                        // Maximum steps allowed
	CurrentStep int        `json:"current_step"`                     // Current step index
	StartedAt   time.Time  `json:"started_at"`                       // Task start time
	CompletedAt *time.Time `json:"completed_at,omitempty"`           // Task completion time
	Error       string     `gorm:"type:text" json:"error,omitempty"` // Error message if failed
	PlanSteps   string     `gorm:"type:text" json:"plan_steps"`      // JSON array of planned steps
}

// TableName specifies the table name
func (UIAgentTask) TableName() string {
	return "uiagent_tasks"
}

// UIAgentStep represents a single step in UI agent execution
type UIAgentStep struct {
	gorm.Model
	TaskID           string     `gorm:"index;size:255" json:"task_id"`      // Task ID
	StepIndex        int        `gorm:"index" json:"step_index"`            // Step index (0-based)
	ActionName       string     `gorm:"size:100" json:"action_name"`        // Action name (Tap, Type, etc.)
	ActionParams     string     `gorm:"type:text" json:"action_params"`     // JSON object of action parameters
	Thinking         string     `gorm:"type:text" json:"thinking"`          // AI thinking process
	Message          string     `gorm:"type:text" json:"message"`           // AI message/answer
	CurrentApp       string     `gorm:"size:255" json:"current_app"`        // Current app name
	ScreenshotBase64 string     `gorm:"type:text" json:"screenshot_base64"` // Screenshot base64 (may be large)
	ScreenshotURL    string     `gorm:"size:1024" json:"screenshot_url"`    // Screenshot URL (if uploaded)
	PageSource       string     `gorm:"type:text" json:"-"`                 // Page source XML (not returned to frontend)
	PageSourceURL    string     `gorm:"size:1024" json:"page_source_url"`   // Page source URL (if uploaded)
	AdbCommand       string     `gorm:"type:text" json:"adb_command"`       // Actual ADB command executed
	AdbOutput        string     `gorm:"type:text" json:"adb_output"`        // ADB command output
	Success          bool       `json:"success"`                            // Whether step succeeded
	Error            string     `gorm:"type:text" json:"error,omitempty"`   // Error message if failed
	StartedAt        time.Time  `json:"started_at"`                         // Step start time
	EndedAt          *time.Time `json:"ended_at,omitempty"`                 // Step end time
	DurationMs       int64      `json:"duration_ms"`                        // Duration in milliseconds
}

// TableName specifies the table name
func (UIAgentStep) TableName() string {
	return "uiagent_steps"
}

// LLMInteraction represents an interaction with LLM (request and response)
type LLMInteraction struct {
	gorm.Model
	TaskID      string    `gorm:"index;size:255" json:"task_id"` // Task ID
	StepIndex   int       `gorm:"index" json:"step_index"`       // Step index (-1 for task planning)
	ModelID     uint      `gorm:"index" json:"model_id"`         // LLM model ID
	RequestType string    `gorm:"size:50" json:"request_type"`   // plan, step, or other
	Request     string    `gorm:"type:text" json:"request"`      // JSON of request (messages, config)
	Response    string    `gorm:"type:text" json:"response"`     // JSON of response (thinking, answer, action)
	RawResponse string    `gorm:"type:text" json:"raw_response"` // Raw LLM response
	TokensUsed  int       `json:"tokens_used,omitempty"`         // Tokens used (if available)
	LatencyMs   int64     `json:"latency_ms"`                    // Request latency in milliseconds
	CreatedAt   time.Time `json:"created_at"`                    // Interaction time
}

// TableName specifies the table name
func (LLMInteraction) TableName() string {
	return "llm_interactions"
}
