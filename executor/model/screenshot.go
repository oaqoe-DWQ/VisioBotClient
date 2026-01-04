package model

import (
	"time"
)

// Screenshot stores metadata for uploaded screenshots and page sources
type Screenshot struct {
	ID             uint       `gorm:"primaryKey" json:"id"`
	DeviceID       string     `gorm:"index;size:255" json:"device_id"`  // device serial number
	TaskID         string     `gorm:"index;size:255" json:"task_id"`    // associated task ID (optional)
	StepIndex      int        `gorm:"index" json:"step_index"`          // step index in task (optional)
	QiniuKey       string     `gorm:"size:512" json:"qiniu_key"`        // file key in qiniu bucket (screenshot)
	QiniuURL       string     `gorm:"size:1024" json:"qiniu_url"`       // full URL to access the image
	PageSourceKey  string     `gorm:"size:512" json:"page_source_key"`  // file key in qiniu bucket (page source txt)
	PageSourceURL  string     `gorm:"size:1024" json:"page_source_url"` // full URL to access the page source
	Base64Data     string     `gorm:"type:text" json:"-"`               // base64 data (not returned in JSON, too large)
	PageSourceData string     `gorm:"type:text" json:"-"`               // page source data (not returned in JSON, too large)
	Width          int        `json:"width"`                            // image width in pixels
	Height         int        `json:"height"`                           // image height in pixels
	FileSize       int64      `json:"file_size"`                        // screenshot file size in bytes
	PageSourceSize int64      `json:"page_source_size"`                 // page source file size in bytes
	ExpiresAt      *time.Time `gorm:"index" json:"expires_at"`          // expiration time (nil = no expiration)
	IsSensitive    bool       `json:"is_sensitive"`                     // whether screenshot failed due to sensitive screen
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}
