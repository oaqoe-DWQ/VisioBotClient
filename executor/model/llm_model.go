package model

import (
	"time"

	"gorm.io/gorm"
)

// LLMModel represents an LLM model configuration
type LLMModel struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	Name                string `gorm:"not null;uniqueIndex" json:"name" binding:"required"` // Model name/alias
	Provider            string `gorm:"not null" json:"provider" binding:"required"`         // openai or volc-ark
	BaseURL             string `gorm:"not null" json:"base_url" binding:"required"`         // API base URL
	APIKey              string `gorm:"not null" json:"api_key" binding:"required"`          // API key
	Model               string `gorm:"not null" json:"model" binding:"required"`            // Model identifier
	SupportFormatOutput bool   `gorm:"default:true" json:"support_format_output"`           // Whether to use formatted output (response_format)
	// ReasoningEffort controls the model's reasoning effort level if supported.
	// Allowed values: "", "minimal", "low", "medium", "high". Empty means not set.
	ReasoningEffort  string `json:"reasoning_effort"`
	IsFirstCallModel bool   `gorm:"default:false" json:"is_first_call_model"` // Whether this is the first call model for task decomposition
}

// TableName specifies the table name for LLMModel
func (LLMModel) TableName() string {
	return "llm_models"
}

// CreateLLMModelRequest represents a request to create an LLM model
type CreateLLMModelRequest struct {
	Name                string `json:"name" binding:"required"`
	Provider            string `json:"provider" binding:"required,oneof=openai volc-ark"`
	BaseURL             string `json:"base_url" binding:"required"`
	APIKey              string `json:"api_key" binding:"required"`
	Model               string `json:"model" binding:"required"`
	SupportFormatOutput *bool  `json:"support_format_output"` // Optional, defaults to true if nil
	ReasoningEffort     string `json:"reasoning_effort"`      // Optional, reasoning effort level
	IsFirstCallModel    *bool  `json:"is_first_call_model"`   // Optional, whether this is the first call model
}

// UpdateLLMModelRequest represents a request to update an LLM model
type UpdateLLMModelRequest struct {
	Name                string `json:"name"`
	Provider            string `json:"provider" binding:"omitempty,oneof=openai volc-ark"`
	BaseURL             string `json:"base_url"`
	APIKey              string `json:"api_key"`
	Model               string `json:"model"`
	SupportFormatOutput *bool  `json:"support_format_output"` // Optional, use pointer to distinguish nil from false
	ReasoningEffort     string `json:"reasoning_effort"`      // Optional, empty string means "no change" for updates
	IsFirstCallModel    *bool  `json:"is_first_call_model"`   // Optional, whether this is the first call model
}

// LLMModelResponse represents a response containing an LLM model
type LLMModelResponse struct {
	Model   *LLMModel `json:"model"`
	Message string    `json:"message,omitempty"`
}

// LLMModelListResponse represents a response containing a list of LLM models
type LLMModelListResponse struct {
	Models []*LLMModel `json:"models"`
	Total  int         `json:"total"`
}

// TestConnectionRequest represents a request to test model connection
type TestConnectionRequest struct {
	ModelID uint `json:"model_id" uri:"id" binding:"required"`
}

// TestConnectionResponse represents a response from connection test
type TestConnectionResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// TestRequestResponse represents a response from request test
type TestRequestResponse struct {
	Success  bool                   `json:"success"`
	Message  string                 `json:"message"`
	Response string                 `json:"response,omitempty"` // Text content for backward compatibility
	Data     map[string]interface{} `json:"data,omitempty"`     // Full response data
}

// DebugChatRequest represents a request for debug chat
type DebugChatRequest struct {
	Message string `json:"message" binding:"required"`
}
