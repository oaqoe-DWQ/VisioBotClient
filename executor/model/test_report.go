package model

import (
	"time"

	"gorm.io/gorm"
)

// TestReport represents a test execution report
type TestReport struct {
	gorm.Model
	ReportID         string     `gorm:"index;size:255" json:"report_id"`            // Unique report ID
	SuiteID          string     `gorm:"index;size:255" json:"suite_id,omitempty"`   // Related suite report id (if any)
	SuiteName        string     `gorm:"size:255" json:"suite_name,omitempty"`       // Suite name snapshot
	ParentReportID   string     `gorm:"size:255" json:"parent_report_id,omitempty"` // Parent report id for child reports
	ReportType       string     `gorm:"size:50" json:"report_type,omitempty"`       // case/suite
	CaseID           uint       `gorm:"index" json:"case_id"`                       // Related UICase ID
	CaseName         string     `gorm:"size:255" json:"case_name"`                  // Case name snapshot
	DeviceID         string     `gorm:"size:255" json:"device_id"`                  // Device used for execution
	ModelID          uint       `gorm:"index" json:"model_id"`                      // Model ID used for recovery
	ModelName        string     `gorm:"size:255" json:"model_name"`                 // Model name used for recovery
	OriginalDeviceID string     `gorm:"size:255" json:"original_device_id"`         // Original device from case
	Status           string     `gorm:"size:50" json:"status"`                      // running/passed/failed
	TotalSteps       int        `json:"total_steps"`                                // Total number of steps
	PassedSteps      int        `json:"passed_steps"`                               // Number of passed steps
	FailedSteps      int        `json:"failed_steps"`                               // Number of failed steps
	SkippedSteps     int        `json:"skipped_steps"`                              // Number of skipped steps
	LLMCallCount     int        `json:"llm_call_count"`                             // Number of LLM calls made
	StartedAt        time.Time  `json:"started_at"`                                 // Execution start time
	CompletedAt      *time.Time `json:"completed_at,omitempty"`                     // Execution completion time
	DurationMs       int64      `json:"duration_ms"`                                // Total duration in milliseconds
	ErrorMessage     string     `gorm:"type:text" json:"error_message,omitempty"`   // Error message if failed
}

// TableName specifies the table name
func (TestReport) TableName() string {
	return "test_reports"
}

// TestReportStep represents a single step in a test execution report
type TestReportStep struct {
	gorm.Model
	ReportID         string     `gorm:"index;size:255" json:"report_id"`           // Report ID
	StepIndex        int        `gorm:"index" json:"step_index"`                   // Step index (0-based)
	ActionName       string     `gorm:"size:100" json:"action_name"`               // Action name (Tap, Type, etc.)
	ActionDesc       string     `gorm:"type:text" json:"action_desc"`              // Action description
	AdbCommand       string     `gorm:"type:text" json:"adb_command"`              // ADB command executed
	Status           string     `gorm:"size:50" json:"status"`                     // passed/failed/llm_recovered/skipped
	AdbOutput        string     `gorm:"type:text" json:"adb_output"`               // ADB command output
	ErrorMessage     string     `gorm:"type:text" json:"error_message,omitempty"`  // Error message if failed
	ScreenshotURL    string     `gorm:"size:1024" json:"screenshot_url,omitempty"` // Screenshot URL
	ScreenshotBase64 string     `gorm:"type:text" json:"-"`                        // Screenshot base64 (not returned)
	LLMUsed          bool       `json:"llm_used"`                                  // Whether LLM was called
	LLMReason        string     `gorm:"size:255" json:"llm_reason,omitempty"`      // Reason for LLM call
	LLMResponse      string     `gorm:"type:text" json:"llm_response,omitempty"`   // LLM response summary
	StartedAt        time.Time  `json:"started_at"`                                // Step start time
	EndedAt          *time.Time `json:"ended_at,omitempty"`                        // Step end time
	DurationMs       int64      `json:"duration_ms"`                               // Step duration in milliseconds
}

// TableName specifies the table name
func (TestReportStep) TableName() string {
	return "test_report_steps"
}

// AdbCaseStep represents a step in an ADB case JSON file
type AdbCaseStep struct {
	Index       int      `json:"index"`
	ActionName  string   `json:"action_name"`
	ActionDesc  string   `json:"action_desc"`
	AdbCommands []string `json:"adb_commands"`
	TimeoutMs   int      `json:"timeout_ms,omitempty"`
	ExpectedApp string   `json:"expected_app,omitempty"`
}

// AdbCaseData represents the structure of an ADB case JSON file
type AdbCaseData struct {
	Name         string        `json:"name"`
	Description  string        `json:"description,omitempty"`
	DeviceID     string        `json:"device_id"`
	SourceTaskID string        `json:"source_task_id"`
	Steps        []AdbCaseStep `json:"steps"`
	CreatedAt    time.Time     `json:"created_at"`
}
