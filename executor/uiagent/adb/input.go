package adb

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"
)

const adbKeyboardIME = "com.android.adbkeyboard/.AdbIME"

// IMEManager manages input method lifecycle across devices.
// It sets ADB keyboard on initialization and restores original IME on cleanup.
type IMEManager struct {
	mu           sync.Mutex
	originalIMEs map[string]string // deviceID -> original IME
	initialized  map[string]bool   // deviceID -> whether ADB keyboard is set
}

var (
	imeManager     *IMEManager
	imeManagerOnce sync.Once
)

// GetIMEManager returns the singleton IME manager instance.
func GetIMEManager() *IMEManager {
	imeManagerOnce.Do(func() {
		imeManager = &IMEManager{
			originalIMEs: make(map[string]string),
			initialized:  make(map[string]bool),
		}
		// Register signal handlers for cleanup
		imeManager.registerSignalHandler()
	})
	return imeManager
}

// registerSignalHandler sets up cleanup on program termination.
func (m *IMEManager) registerSignalHandler() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	go func() {
		<-c
		m.RestoreAll()
		os.Exit(0)
	}()
}

// InitDevice initializes ADB keyboard for a device.
// Should be called once when starting to use a device.
func (m *IMEManager) InitDevice(deviceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.initialized[deviceID] {
		return nil // Already initialized
	}

	// Get current IME
	cmd := buildADBCommand(deviceID, "shell", "settings", "get", "secure", "default_input_method")
	output, err := cmd.Output()
	zap.L().Info("ADB IME check",
		zap.String("device_id", deviceID),
		zap.String("adb_command", cmd.String()),
		zap.String("adb_output", strings.TrimSpace(string(output))),
		zap.Error(err),
	)
	if err != nil {
		return fmt.Errorf("get current IME failed: %w", err)
	}
	originalIME := strings.TrimSpace(string(output))
	m.originalIMEs[deviceID] = originalIME

	// Switch to ADB Keyboard if not already set
	if !strings.Contains(originalIME, adbKeyboardIME) {
		cmd = buildADBCommand(deviceID, "shell", "ime", "set", adbKeyboardIME)
		out, runErr := cmd.CombinedOutput()
		zap.L().Info("ADB IME set",
			zap.String("device_id", deviceID),
			zap.String("adb_command", cmd.String()),
			zap.String("adb_output", strings.TrimSpace(string(out))),
			zap.Error(runErr),
		)
		if runErr != nil {
			return fmt.Errorf("set ADB keyboard failed: %w", runErr)
		}
		time.Sleep(120 * time.Millisecond)
	}

	m.initialized[deviceID] = true
	return nil
}

// RestoreDevice restores the original IME for a specific device.
func (m *IMEManager) RestoreDevice(deviceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.initialized[deviceID] {
		return nil // Not initialized, nothing to restore
	}

	originalIME := m.originalIMEs[deviceID]
	if originalIME != "" && !strings.Contains(originalIME, adbKeyboardIME) {
		cmd := buildADBCommand(deviceID, "shell", "ime", "set", originalIME)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("restore keyboard failed: %w", err)
		}
	}

	delete(m.initialized, deviceID)
	delete(m.originalIMEs, deviceID)
	return nil
}

// RestoreAll restores original IMEs for all initialized devices.
// Called automatically on program termination.
func (m *IMEManager) RestoreAll() {
	m.mu.Lock()
	devices := make([]string, 0, len(m.initialized))
	for deviceID := range m.initialized {
		devices = append(devices, deviceID)
	}
	m.mu.Unlock()

	for _, deviceID := range devices {
		_ = m.RestoreDevice(deviceID)
	}
}

// Cleanup is an alias for RestoreAll, can be called explicitly.
func (m *IMEManager) Cleanup() {
	m.RestoreAll()
}

// TypeText types text into the currently focused input field.
// It ensures ADB keyboard is set via IME manager, then uses broadcast for unicode support.
// Falls back to `adb shell input text` when AdbKeyboard is unavailable.
func TypeText(text string, deviceID string) error {
	if text == "" {
		return nil
	}

	// Ensure ADB keyboard is initialized for this device
	if err := GetIMEManager().InitDevice(deviceID); err != nil {
		// Log warning but continue - might still work with fallback
		_ = err
	}

	// Try ADB Keyboard broadcast (handles unicode reliably when AdbKeyboard is installed).
	if err := sendADBKeyboardBroadcast(text, deviceID); err == nil {
		time.Sleep(80 * time.Millisecond)
		return nil
	} else {
		zap.L().Warn("ADB keyboard broadcast failed, falling back to input text",
			zap.String("device_id", deviceID),
			zap.String("text", text),
			zap.Error(err),
		)
	}

	// Fallback to built-in `adb shell input text` for devices without AdbKeyboard.
	escaped := escapeForInputText(text)
	cmd := buildADBCommand(deviceID, "shell", "sh", "-c", fmt.Sprintf("input text %s", escaped))
	out, runErr := cmd.CombinedOutput()
	zap.L().Info("ADB input text fallback",
		zap.String("device_id", deviceID),
		zap.String("adb_command", cmd.String()),
		zap.String("adb_output", strings.TrimSpace(string(out))),
		zap.Error(runErr),
	)
	if runErr != nil {
		return fmt.Errorf("type text failed: %w", runErr)
	}
	time.Sleep(80 * time.Millisecond)
	return nil
}

// sendADBKeyboardBroadcast uses AdbKeyboard broadcast to input text.
func sendADBKeyboardBroadcast(text string, deviceID string) error {
	encodedText := base64.StdEncoding.EncodeToString([]byte(text))
	cmd := buildADBCommand(deviceID, "shell", "am", "broadcast", "-a", "ADB_INPUT_B64", "--es", "msg", encodedText)
	out, err := cmd.CombinedOutput()
	zap.L().Info("ADB keyboard broadcast",
		zap.String("device_id", deviceID),
		zap.String("adb_command", cmd.String()),
		zap.String("adb_output", strings.TrimSpace(string(out))),
		zap.Error(err),
	)
	if err != nil {
		return fmt.Errorf("broadcast failed: %w; output: %s", err, strings.TrimSpace(string(out)))
	}
	outStr := string(out)
	// If no receiver handled the broadcast, force a fallback.
	if strings.Contains(outStr, "0 target") || strings.Contains(outStr, "result=-1") {
		return fmt.Errorf("adb keyboard not available: %s", strings.TrimSpace(outStr))
	}
	return nil
}

// escapeForInputText prepares text for `adb shell input text` by escaping shell metacharacters and spaces.
func escapeForInputText(text string) string {
	// Replace newlines to avoid breaking the command; convert spaces to %s per `input text` requirement.
	s := strings.ReplaceAll(text, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, " ", "%s")
	// Escape single quotes for sh -c: ' becomes '\'' .
	s = strings.ReplaceAll(s, "'", "'\"'\"'")
	return "'" + s + "'"
}

// ClearText clears text in the currently focused input field.
func ClearText(deviceID string) error {
	cmd := buildADBCommand(deviceID, "shell", "am", "broadcast", "-a", "ADB_CLEAR_TEXT")
	out, err := cmd.CombinedOutput()
	zap.L().Info("ADB clear text",
		zap.String("device_id", deviceID),
		zap.String("adb_command", cmd.String()),
		zap.String("adb_output", strings.TrimSpace(string(out))),
		zap.Error(err),
	)
	if err != nil {
		return fmt.Errorf("clear text failed: %w", err)
	}
	time.Sleep(500 * time.Millisecond)
	return nil
}

// DetectAndSetADBKeyboard detects current keyboard and switches to ADB Keyboard if needed.
// Returns the original keyboard IME identifier for later restoration.
// Deprecated: Use GetIMEManager().InitDevice() instead for lifecycle management.
func DetectAndSetADBKeyboard(deviceID string) (string, error) {
	mgr := GetIMEManager()
	mgr.mu.Lock()
	originalIME := mgr.originalIMEs[deviceID]
	mgr.mu.Unlock()

	if err := mgr.InitDevice(deviceID); err != nil {
		return "", err
	}
	return originalIME, nil
}

// RestoreKeyboard restores the original keyboard IME.
// Deprecated: Use GetIMEManager().RestoreDevice() instead for lifecycle management.
func RestoreKeyboard(ime string, deviceID string) error {
	return GetIMEManager().RestoreDevice(deviceID)
}
