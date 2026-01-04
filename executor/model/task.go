package model

import "time"

// TaskStatus represents the current state of a task
type TaskStatus string

const (
	TaskStatusQueued    TaskStatus = "queued"
	TaskStatusRunning   TaskStatus = "running"
	TaskStatusPaused    TaskStatus = "paused"
	TaskStatusSucceeded TaskStatus = "succeeded"
	TaskStatusFailed    TaskStatus = "failed"
	TaskStatusStopped   TaskStatus = "stopped"
)

// Task represents a UI automation task
type Task struct {
	ID          string            `json:"id"`
	Prompt      string            `json:"prompt"`                 // User's natural language instruction
	DeviceID    string            `json:"device_id"`              // Target device serial
	Platform    string            `json:"platform"`               // android/ios/browser
	Status      TaskStatus        `json:"status"`                 // Current status
	MaxSteps    int               `json:"max_steps,omitempty"`    // Maximum steps to execute
	Timeout     int               `json:"timeout,omitempty"`      // Timeout in seconds
	CreatedAt   time.Time         `json:"created_at"`             // Task creation time
	StartedAt   *time.Time        `json:"started_at,omitempty"`   // Task start time
	CompletedAt *time.Time        `json:"completed_at,omitempty"` // Task completion time
	Steps       []Step            `json:"steps,omitempty"`        // Executed steps
	Error       string            `json:"error,omitempty"`        // Error message if failed
	Config      map[string]string `json:"config,omitempty"`       // Additional configuration
}

// Step represents a single execution step in a task
type Step struct {
	Index      int        `json:"index"`
	Action     string     `json:"action"`                // Action type: tap, swipe, input, etc.
	Params     StepParams `json:"params,omitempty"`      // Action parameters
	Thought    string     `json:"thought,omitempty"`     // AI's reasoning (optional)
	Screenshot string     `json:"screenshot,omitempty"`  // Screenshot path/URL
	StartTime  time.Time  `json:"start_time"`            // Step start time
	EndTime    *time.Time `json:"end_time,omitempty"`    // Step end time
	DurationMs int64      `json:"duration_ms,omitempty"` // Duration in milliseconds
	Success    bool       `json:"success"`               // Whether step succeeded
	Error      string     `json:"error,omitempty"`       // Error message if failed
	DriverType string     `json:"driver_type,omitempty"` // adb/uia2 - which driver was used
	AdbCommand string     `json:"adb_command,omitempty"` // ADB command executed (if applicable)
	AdbOutput  string     `json:"adb_output,omitempty"`  // ADB command output (if applicable)
}

// StepParams contains parameters for a step action
type StepParams struct {
	X           float64 `json:"x,omitempty"`
	Y           float64 `json:"y,omitempty"`
	FromX       float64 `json:"from_x,omitempty"`
	FromY       float64 `json:"from_y,omitempty"`
	ToX         float64 `json:"to_x,omitempty"`
	ToY         float64 `json:"to_y,omitempty"`
	Text        string  `json:"text,omitempty"`
	Selector    string  `json:"selector,omitempty"`
	Direction   string  `json:"direction,omitempty"`
	Duration    float64 `json:"duration,omitempty"`
	PackageName string  `json:"package_name,omitempty"`
	DriverType  string  `json:"driver_type,omitempty"` // Specify driver for this action
}

// CreateTaskRequest is the request body for creating a new task
type CreateTaskRequest struct {
	Prompt   string            `json:"prompt" binding:"required"`
	DeviceID string            `json:"device_id" binding:"required"`
	Platform string            `json:"platform" binding:"required"`
	MaxSteps int               `json:"max_steps,omitempty"`
	Timeout  int               `json:"timeout,omitempty"`
	Config   map[string]string `json:"config,omitempty"`
}

// TaskResponse is the API response for task operations
type TaskResponse struct {
	Task    *Task  `json:"task,omitempty"`
	Message string `json:"message,omitempty"`
}

// TaskListResponse is the API response for listing tasks
type TaskListResponse struct {
	Tasks []*Task `json:"tasks"`
	Total int     `json:"total"`
}
