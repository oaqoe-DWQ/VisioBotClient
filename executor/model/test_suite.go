package model

import (
	"time"

	"gorm.io/gorm"
)

// TestSuite represents a collection of test cases (用例集)
type TestSuite struct {
	gorm.Model
	Name        string          `gorm:"size:255" json:"name"`
	Description string          `gorm:"type:text" json:"description,omitempty"`
	Steps       []TestSuiteStep `gorm:"foreignKey:SuiteID" json:"steps,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

// TestSuiteStep represents a direct reference to a UICaseStep in a TestSuite
// This allows flexible step composition without modifying original cases
type TestSuiteStep struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	SuiteID     uint      `gorm:"index" json:"suite_id"`                  // Related TestSuite ID
	StepIndex   int       `gorm:"index" json:"step_index"`                // Step index in the suite (0-based)
	CaseID      uint      `gorm:"index" json:"case_id"`                   // Original UICase ID
	CaseStepID  uint      `gorm:"index" json:"case_step_id"`              // Original UICaseStep ID
	ActionName  string    `gorm:"size:100" json:"action_name"`            // Action name (copied from UICaseStep)
	ActionDesc  string    `gorm:"type:text" json:"action_desc"`           // Action description (copied from UICaseStep)
	AdbCommand  string    `gorm:"type:text" json:"adb_command"`           // ADB command (copied from UICaseStep)
	TimeoutMs   int       `json:"timeout_ms,omitempty"`                   // Timeout (copied from UICaseStep)
	ExpectedApp string    `gorm:"size:255" json:"expected_app,omitempty"` // Expected app (copied from UICaseStep)
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (TestSuite) TableName() string {
	return "test_suites"
}

func (TestSuiteStep) TableName() string {
	return "test_suite_steps"
}
