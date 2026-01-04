package main

import "time"

// Build variables: these are intentionally vars (not const) so they can be
// overwritten at link time with -ldflags "-X main.BuildVersion=..." when building.
var (
	// BuildVersion is the user-visible version string. Example: "V1.0.0-Windows-amd64"
	BuildVersion = "v0.1.2-macOS-amd64"
	// BuildVersionEndTime is the end-of-life timestamp in local time.
	// Format: "YYYY-MM-DD HH:MM:SS"
	BuildVersionEndTime = "2026-06-29 23:59:59"
)

// BuildVersionEnd parses BuildVersionEndTime to time.Time (local).
func BuildVersionEnd() (time.Time, error) {
	return time.ParseInLocation("2006-01-02 15:04:05", BuildVersionEndTime, time.Local)
}
