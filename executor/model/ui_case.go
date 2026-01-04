package model

import (
	"time"

	"gorm.io/datatypes"
)

// UICase stores metadata for exported UIAgent httprunner cases.
type UICase struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	Name        string         `gorm:"uniqueIndex;size:255" json:"name"`
	PackageName string         `gorm:"size:255" json:"package_name"` // App package name for the case
	Format      string         `gorm:"size:16" json:"format"`        // yml|json
	DeviceID    string         `gorm:"size:255" json:"device_id"`
	Tags        string         `gorm:"size:512" json:"tags"`     // comma-separated or JSON string
	Remarks     string         `gorm:"size:1024" json:"remarks"` // optional note
	RunMetrics  datatypes.JSON `json:"run_metrics"`              // e.g. {"duration_ms":123,"steps":5,"success":true}
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

// TableName specifies the table name
func (UICase) TableName() string {
	return "ui_cases"
}

// UICaseStep represents a single step in a UI case
type UICaseStep struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	CaseID      uint      `gorm:"index" json:"case_id"`                   // Related UICase ID
	StepIndex   int       `gorm:"index" json:"step_index"`                // Step index (0-based)
	ActionName  string    `gorm:"size:100" json:"action_name"`            // Action name (Tap, Type, Launch, etc.)
	ActionDesc  string    `gorm:"type:text" json:"action_desc"`           // Action description
	AdbCommand  string    `gorm:"type:text" json:"adb_command"`           // ADB command to execute
	TimeoutMs   int       `json:"timeout_ms,omitempty"`                   // Timeout in milliseconds
	ExpectedApp string    `gorm:"size:255" json:"expected_app,omitempty"` // Expected app package name for verification
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TableName specifies the table name
func (UICaseStep) TableName() string {
	return "ui_cases_step"
}
