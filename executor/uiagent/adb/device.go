package adb

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/lingcetech/visiobotclient/executor/config"
)

// Tap performs a tap gesture.
//
// Coordinate formats supported:
// - ratio: x,y in [0,1]
// - relative: x,y in [0,1000] (where 1000 means 100%)
// - absolute: x,y in pixels (fallback when values are out of the above ranges)
//
// Returns command string and output for persistence.
func Tap(x, y float64, deviceID string) (string, string, error) {
	absX, absY, err := convertToAbsolute(x, y, deviceID)
	if err != nil {
		return "", "", fmt.Errorf("convert coordinates: %w", err)
	}

	cmd := buildADBCommand(deviceID, "shell", "input", "tap", strconv.Itoa(absX), strconv.Itoa(absY))
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return cmd.String(), string(out), fmt.Errorf("tap failed: %w", runErr)
	}
	time.Sleep(1 * time.Second) // Delay after tap
	return cmd.String(), string(out), nil
}

// DoubleTap performs a double tap at the specified coordinates.
func DoubleTap(x, y float64, deviceID string) (string, string, error) {
	absX, absY, err := convertToAbsolute(x, y, deviceID)
	if err != nil {
		return "", "", fmt.Errorf("convert coordinates: %w", err)
	}

	cmd1 := buildADBCommand(deviceID, "shell", "input", "tap", strconv.Itoa(absX), strconv.Itoa(absY))
	out1, runErr1 := cmd1.CombinedOutput()
	if runErr1 != nil {
		return cmd1.String(), string(out1), fmt.Errorf("double tap failed: %w", runErr1)
	}
	time.Sleep(100 * time.Millisecond)

	cmd2 := buildADBCommand(deviceID, "shell", "input", "tap", strconv.Itoa(absX), strconv.Itoa(absY))
	out2, runErr2 := cmd2.CombinedOutput()
	combinedOut := strings.TrimSpace(string(out1) + "\n" + string(out2))
	if runErr2 != nil {
		return cmd2.String(), combinedOut, fmt.Errorf("double tap failed: %w", runErr2)
	}
	time.Sleep(1 * time.Second)
	combinedCmd := cmd1.String() + " && " + cmd2.String()
	return combinedCmd, combinedOut, nil
}

// LongPress performs a long press at the specified coordinates.
func LongPress(x, y float64, durationMs int, deviceID string) (string, string, error) {
	absX, absY, err := convertToAbsolute(x, y, deviceID)
	if err != nil {
		return "", "", fmt.Errorf("convert coordinates: %w", err)
	}

	if durationMs <= 0 {
		durationMs = 3000 // Default 3 seconds
	}

	cmd := buildADBCommand(deviceID, "shell", "input", "swipe",
		strconv.Itoa(absX), strconv.Itoa(absY),
		strconv.Itoa(absX), strconv.Itoa(absY),
		strconv.Itoa(durationMs))
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return cmd.String(), string(out), fmt.Errorf("long press failed: %w", runErr)
	}
	time.Sleep(1 * time.Second)
	return cmd.String(), string(out), nil
}

// Swipe performs a swipe gesture.
//
// Coordinate formats supported: see Tap().
func Swipe(fromX, fromY, toX, toY float64, deviceID string) (string, string, error) {
	absFromX, absFromY, err := convertToAbsolute(fromX, fromY, deviceID)
	if err != nil {
		return "", "", fmt.Errorf("convert start coordinates: %w", err)
	}
	absToX, absToY, err := convertToAbsolute(toX, toY, deviceID)
	if err != nil {
		return "", "", fmt.Errorf("convert end coordinates: %w", err)
	}

	// Calculate duration based on distance
	distSq := float64((absFromX-absToX)*(absFromX-absToX) + (absFromY-absToY)*(absFromY-absToY))
	durationMs := int(distSq / 1000.0)
	if durationMs < 1000 {
		durationMs = 1000
	} else if durationMs > 2000 {
		durationMs = 2000
	}

	cmd := buildADBCommand(deviceID, "shell", "input", "swipe",
		strconv.Itoa(absFromX), strconv.Itoa(absFromY),
		strconv.Itoa(absToX), strconv.Itoa(absToY),
		strconv.Itoa(durationMs))
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return cmd.String(), string(out), fmt.Errorf("swipe failed: %w", runErr)
	}
	time.Sleep(1 * time.Second)
	return cmd.String(), string(out), nil
}

// Back presses the back button.
func Back(deviceID string) (string, string, error) {
	cmd := buildADBCommand(deviceID, "shell", "input", "keyevent", "4")
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return cmd.String(), string(out), fmt.Errorf("back failed: %w", runErr)
	}
	time.Sleep(1 * time.Second)
	return cmd.String(), string(out), nil
}

// Home presses the home button.
func Home(deviceID string) (string, string, error) {
	cmd := buildADBCommand(deviceID, "shell", "input", "keyevent", "KEYCODE_HOME")
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return cmd.String(), string(out), fmt.Errorf("home failed: %w", runErr)
	}
	time.Sleep(1 * time.Second)
	return cmd.String(), string(out), nil
}

// LaunchApp launches an app by package name.
func LaunchApp(packageName string, deviceID string) (string, string, error) {
	cmd := buildADBCommand(deviceID, "shell", "monkey", "-p", packageName,
		"-c", "android.intent.category.LAUNCHER", "1")
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return cmd.String(), string(out), fmt.Errorf("launch app failed: %w", runErr)
	}
	time.Sleep(2 * time.Second) // Longer delay for app launch
	return cmd.String(), string(out), nil
}

// ForceStopApp force stops an app by package name.
func ForceStopApp(packageName string, deviceID string) (string, string, error) {
	cmd := buildADBCommand(deviceID, "shell", "am", "force-stop", packageName)
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return cmd.String(), string(out), fmt.Errorf("force stop app failed: %w", runErr)
	}
	time.Sleep(500 * time.Millisecond)
	return cmd.String(), string(out), nil
}

// GetCurrentApp gets the current foreground app package name.
func GetCurrentApp(deviceID string) (string, error) {
	// Try dumpsys window first
	cmd := buildADBCommand(deviceID, "shell", "dumpsys", "window", "windows")
	output, err := cmd.Output()
	if err == nil {
		outputStr := string(output)
		// Look for mCurrentFocus or mFocusedApp line
		lines := strings.Split(outputStr, "\n")
		for _, line := range lines {
			if strings.Contains(line, "mCurrentFocus") || strings.Contains(line, "mFocusedApp") {
				// Extract package name: com.xxx.xxx
				re := regexp.MustCompile(`(com\.[^}/\s]+)`)
				matches := re.FindStringSubmatch(line)
				if len(matches) >= 2 && matches[1] != "" {
					return matches[1], nil
				}
			}
		}
	}

	// Fallback: try dumpsys activity
	cmd2 := buildADBCommand(deviceID, "shell", "dumpsys", "activity", "activities")
	output2, err2 := cmd2.Output()
	if err2 == nil {
		outputStr := string(output2)
		lines := strings.Split(outputStr, "\n")
		for _, line := range lines {
			if strings.Contains(line, "mResumedActivity") {
				re := regexp.MustCompile(`(com\.[^}/\s]+)`)
				matches := re.FindStringSubmatch(line)
				if len(matches) >= 2 && matches[1] != "" {
					return matches[1], nil
				}
			}
		}
	}

	return "", fmt.Errorf("could not detect current app")
}

// GetScreenSize gets the screen size in pixels.
func GetScreenSize(deviceID string) (width, height int, err error) {
	cmd := buildADBCommand(deviceID, "shell", "wm", "size")
	output, err := cmd.Output()
	if err != nil {
		return 0, 0, fmt.Errorf("get screen size failed: %w", err)
	}

	// Parse output: Physical size: 1080x2340 or 1080x2340
	outputStr := strings.TrimSpace(string(output))

	// Try to match "Physical size: WIDTHxHEIGHT" or "WIDTHxHEIGHT"
	re := regexp.MustCompile(`(\d+)x(\d+)`)
	matches := re.FindStringSubmatch(outputStr)
	if len(matches) >= 3 {
		width, err1 := strconv.Atoi(matches[1])
		height, err2 := strconv.Atoi(matches[2])
		if err1 == nil && err2 == nil {
			return width, height, nil
		}
	}

	return 0, 0, fmt.Errorf("failed to parse screen size from: %s", outputStr)
}

// convertToAbsolute converts coordinates to absolute pixels.
//
// Coordinate formats supported:
// - ratio: x,y in [0,1]
// - relative: x,y in [0,999] (Phone Agent compatible, where 999 means 100%)
// - absolute: x,y in pixels (fallback when values > 999)
func convertToAbsolute(x, y float64, deviceID string) (int, int, error) {
	width, height, err := GetScreenSize(deviceID)
	if err != nil {
		return 0, 0, err
	}

	// Prefer ratio (0-1 range).
	if x >= 0 && x <= 1 && y >= 0 && y <= 1 {
		absX := int(x * float64(width))
		absY := int(y * float64(height))
		absX, absY = clampToScreen(absX, absY, width, height)
		return absX, absY, nil
	}

	// Support 0-999 relative coordinates (Phone Agent compatible).
	// This is the standard coordinate system for LLM instructions.
	if x >= 0 && x <= 999 && y >= 0 && y <= 999 {
		xRatio := x / 999.0
		yRatio := y / 999.0
		absX := int(xRatio * float64(width))
		absY := int(yRatio * float64(height))
		absX, absY = clampToScreen(absX, absY, width, height)
		return absX, absY, nil
	}

	// Fallback: treat as absolute pixels (for values > 999).
	absX, absY := clampToScreen(int(x), int(y), width, height)
	return absX, absY, nil
}

func clampToScreen(x, y, width, height int) (int, int) {
	if width <= 0 {
		width = 1
	}
	if height <= 0 {
		height = 1
	}

	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x >= width {
		x = width - 1
	}
	if y >= height {
		y = height - 1
	}
	return x, y
}

// GetADBPath returns the path to adb executable, using configured path if available
func GetADBPath() string {
	adbName := "adb"
	if runtime.GOOS == "windows" {
		adbName = "adb.exe"
	}

	// Check if we have a configured ADB path
	cfg := config.GetConfig()
	if cfg != nil && cfg.ADB.Path != "" {
		// Use configured ADB path
		return filepath.Join(cfg.ADB.Path, adbName)
	}

	// Fallback to system PATH
	return adbName
}

// buildADBCommand builds an ADB command with optional device specifier.
func buildADBCommand(deviceID string, args ...string) *exec.Cmd {
	var cmdArgs []string
	if deviceID != "" {
		cmdArgs = append(cmdArgs, "-s", deviceID)
	}
	cmdArgs = append(cmdArgs, args...)

	return exec.Command(GetADBPath(), cmdArgs...)
}
