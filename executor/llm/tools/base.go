package tools

import (
	"context"
)

// UIRunner defines the interface for executing UI operations on a device.
// This is implemented by the actual runner (e.g., ADBRunner, HRPRunner).
type UIRunner interface {
	// Tap performs a tap at the specified coordinates
	Tap(ctx context.Context, x, y int) error
	// Swipe performs a swipe from start to end coordinates
	Swipe(ctx context.Context, startX, startY, endX, endY int) error
	// Type inputs text at the current focused element
	Type(ctx context.Context, text string) error
	// Launch starts an application by package name
	Launch(ctx context.Context, packageName string) error
	// Back presses the back button
	Back(ctx context.Context) error
	// Home presses the home button
	Home(ctx context.Context) error
	// Wait waits for the specified duration in milliseconds
	Wait(ctx context.Context, durationMs int) error
	// LongPress performs a long press at the specified coordinates
	LongPress(ctx context.Context, x, y int, durationMs int) error
	// DoubleTap performs a double tap at the specified coordinates
	DoubleTap(ctx context.Context, x, y int) error
}

// Platform defines the interface for platform-specific operations.
// This is implemented by platform implementations (e.g., Android platform).
type Platform interface {
	// CaptureState captures the current screen state (screenshot + page source)
	CaptureState(ctx context.Context) (*ScreenState, error)
	// DeviceID returns the device identifier
	DeviceID() string
	// GetInstalledApps returns a map of app name to package name
	GetInstalledApps(ctx context.Context) (map[string]string, error)
}

// ScreenState represents the current state of the device screen.
type ScreenState struct {
	App              string                 // Current foreground app package name
	ScreenshotBase64 string                 // Base64 encoded screenshot
	PageSource       string                 // XML page source
	Extras           map[string]interface{} // Additional state information
}

// ToolResult represents the result of a tool execution.
type ToolResult struct {
	Success bool        // Whether the tool executed successfully
	Message string      // Human-readable result message
	Data    interface{} // Optional additional data
}

// FormatSuccess returns a success result string.
func FormatSuccess(message string) string {
	return "Success: " + message
}

// FormatError returns an error result string.
func FormatError(err error) string {
	return "Error: " + err.Error()
}
