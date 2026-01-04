package device

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/lingcetech/lingce/httprunner/uixt"
)

const (
	adbKeyboardIME = "com.android.adbkeyboard/.AdbIME"
)

// StartADBKeyboardSession should be called once at the start of a run/session.
// It switches the device IME to ADB Keyboard if necessary, warms it up, and returns
// the original IME string which must be passed to EndADBKeyboardSession for restoration.
func StartADBKeyboardSession(driver uixt.IDriver) (string, error) {
	dev, err := getAndroidDevice(driver)
	if err != nil {
		return "", err
	}

	originalIME, err := getCurrentIME(dev)
	if err != nil {
		return "", err
	}

	// Switch to ADB Keyboard if needed (do this once at session start)
	if !strings.Contains(originalIME, adbKeyboardIME) {
		if err := setIME(dev, adbKeyboardIME); err != nil {
			return "", fmt.Errorf("failed to set ADB keyboard IME: %w", err)
		}
		// Give IME a brief moment to become active
		time.Sleep(200 * time.Millisecond)
		// Warm up: ensure receiver is ready
		_ = adbBroadcast(dev, "ADB_CLEAR_TEXT", nil)
		time.Sleep(150 * time.Millisecond)
	}
	return originalIME, nil
}

// EndADBKeyboardSession restores the original IME saved from StartADBKeyboardSession.
// Call this once at the end of the run/session.
func EndADBKeyboardSession(driver uixt.IDriver, originalIME string) error {
	dev, err := getAndroidDevice(driver)
	if err != nil {
		return err
	}

	// Only restore if we actually changed it originally.
	if originalIME != "" && !strings.Contains(originalIME, adbKeyboardIME) {
		if err := setIME(dev, originalIME); err != nil {
			return fmt.Errorf("failed to restore original IME: %w", err)
		}
		// brief pause for IME restoration
		time.Sleep(150 * time.Millisecond)
	}
	return nil
}

// InputTextWithADBKeyboard assumes the session has already switched to ADB Keyboard
// (via StartADBKeyboardSession). It no longer switches/restores IME during input to
// avoid focus loss when changing IME mid-input. It only sends broadcasts to input text.
func InputTextWithADBKeyboard(driver uixt.IDriver, text string) error {
	dev, err := getAndroidDevice(driver)
	if err != nil {
		return err
	}

	// Clear existing text (ADB Keyboard receiver)
	_ = adbBroadcast(dev, "ADB_CLEAR_TEXT", nil)
	// Small delay to ensure clear has taken effect
	time.Sleep(150 * time.Millisecond)

	// Type text via base64 broadcast
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	if err := adbBroadcast(dev, "ADB_INPUT_B64", map[string]string{"msg": encoded}); err != nil {
		return fmt.Errorf("failed to send ADB_INPUT_B64 broadcast: %w", err)
	}
	// Small delay to ensure input has been processed
	time.Sleep(150 * time.Millisecond)

	return nil
}

func getAndroidDevice(driver uixt.IDriver) (*uixt.AndroidDevice, error) {
	if driver == nil {
		return nil, fmt.Errorf("driver is nil")
	}
	if driver.GetDevice() == nil {
		return nil, fmt.Errorf("driver device is nil")
	}
	dev, ok := driver.GetDevice().(*uixt.AndroidDevice)
	if !ok {
		return nil, fmt.Errorf("device is not AndroidDevice")
	}
	return dev, nil
}

func getCurrentIME(dev *uixt.AndroidDevice) (string, error) {
	out, err := dev.RunShellCommand("settings", "get", "secure", "default_input_method")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func setIME(dev *uixt.AndroidDevice, ime string) error {
	// Use exact component when provided.
	_, err := dev.RunShellCommand("ime", "set", ime)
	return err
}

func adbBroadcast(dev *uixt.AndroidDevice, action string, extras map[string]string) error {
	args := []string{"broadcast", "-a", action}
	for k, v := range extras {
		args = append(args, "--es", k, v)
	}
	_, err := dev.RunShellCommand("am", args...)
	return err
}
