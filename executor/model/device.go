package model

import (
	"time"

	"gorm.io/gorm"
)

// DeviceStatus represents the device connection status
type DeviceStatus string

const (
	DeviceStatusOnline       DeviceStatus = "online"
	DeviceStatusOffline      DeviceStatus = "offline"
	DeviceStatusUnauthorized DeviceStatus = "unauthorized"
)

// Device represents a connected device (API response model)
type Device struct {
	Name       string       `json:"name,omitempty"`        // Editable display name
	Serial     string       `json:"serial"`                // Device serial number
	Platform   string       `json:"platform"`              // android/ios/harmony
	Status     DeviceStatus `json:"status"`                // Connection status
	Model      string       `json:"model,omitempty"`       // Device model
	Brand      string       `json:"brand,omitempty"`       // Device brand
	OSVersion  string       `json:"os_version,omitempty"`  // OS version
	ScreenSize ScreenSize   `json:"screen_size,omitempty"` // Screen resolution
	DriverType string       `json:"driver_type,omitempty"` // Current driver type: adb/uia2/composite
	UIA2Ready  bool         `json:"uia2_ready,omitempty"`  // Whether UIA2 server is available
}

// DeviceRecord represents a device record in the database
type DeviceRecord struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	Serial       string       `gorm:"uniqueIndex;not null" json:"serial"` // Device serial number (unique)
	Name         string       `json:"name,omitempty"`                     // Editable display name
	Platform     string       `gorm:"default:'android'" json:"platform"`  // android/ios/harmony
	Status       DeviceStatus `gorm:"default:'offline'" json:"status"`    // Connection status
	Model        string       `json:"model,omitempty"`                    // Device model
	Brand        string       `json:"brand,omitempty"`                    // Device brand
	OSVersion    string       `json:"os_version,omitempty"`               // OS version
	ScreenWidth  int          `json:"screen_width,omitempty"`             // Screen width
	ScreenHeight int          `json:"screen_height,omitempty"`            // Screen height
	LastSeenAt   time.Time    `json:"last_seen_at,omitempty"`             // Last time device was detected
}

// TableName specifies the table name for DeviceRecord
func (DeviceRecord) TableName() string {
	return "devices"
}

// ToDevice converts DeviceRecord to Device API model
func (d *DeviceRecord) ToDevice() *Device {
	device := &Device{
		Serial:    d.Serial,
		Name:      d.Name,
		Platform:  d.Platform,
		Status:    d.Status,
		Model:     d.Model,
		Brand:     d.Brand,
		OSVersion: d.OSVersion,
	}
	if d.ScreenWidth > 0 && d.ScreenHeight > 0 {
		device.ScreenSize = ScreenSize{
			Width:  d.ScreenWidth,
			Height: d.ScreenHeight,
		}
	}
	return device
}

// ScreenSize represents device screen dimensions
type ScreenSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// DeviceListResponse is the API response for listing devices
type DeviceListResponse struct {
	Devices []*Device `json:"devices"`
	Total   int       `json:"total"`
}

// DeviceResponse is the API response for device operations
type DeviceResponse struct {
	Device  *Device `json:"device,omitempty"`
	Message string  `json:"message,omitempty"`
}
