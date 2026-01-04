package android

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"github.com/lingcetech/lingce/httprunner/uixt"
	"github.com/lingcetech/visiobotclient/executor/llm"
	"github.com/lingcetech/visiobotclient/executor/service/device"
	"github.com/lingcetech/visiobotclient/executor/service/screenshot"
	"github.com/lingcetech/visiobotclient/executor/uiagent"
	"github.com/lingcetech/visiobotclient/executor/uiagent/adb"
	"github.com/lingcetech/visiobotclient/executor/uiagent/api"
	"go.uber.org/zap"
)

// AndroidPlatform implements Platform using UIRunner to perform actions.
type AndroidPlatform struct {
	deviceID string
	runner   api.LowLevelRunner
	driver   uixt.IDriver // optional, for screenshot capture
}

// New creates an AndroidPlatform bound to a device and runner.
func New(deviceID string, r api.LowLevelRunner) api.PlatformRunner {
	return &AndroidPlatform{
		deviceID: deviceID,
		runner:   r,
	}
}

// SetDriver sets the driver for screenshot capture
func (p *AndroidPlatform) SetDriver(driver interface{}) {
	if driver == nil {
		p.driver = nil
		return
	}
	if d, ok := driver.(uixt.IDriver); ok {
		p.driver = d
	} else {
		// ignore incompatible driver types
		p.driver = nil
	}
}

// CaptureState captures screenshot and current app state
func (p *AndroidPlatform) CaptureState(ctx context.Context) (uiagent.ScreenInfo, error) {
	zap.L().Info("AndroidPlatform.CaptureState started", zap.String("device_id", p.deviceID))
	screenInfo := uiagent.ScreenInfo{
		App:              "",
		ScreenshotBase64: "",
		Extras:           map[string]interface{}{"device_id": p.deviceID},
	}

	// Try to get driver if not set
	if p.driver == nil {
		zap.L().Info("driver not set, getting from device manager")
		driver, err := device.Manager.GetDriver(p.deviceID)
		if err != nil {
			zap.L().Warn("failed to get driver", zap.Error(err))
			// If driver not available, return empty state
			return screenInfo, nil
		}
		p.driver = driver
		zap.L().Info("driver obtained successfully")
	}

	// Capture screenshot and page source
	zap.L().Info("calling CaptureWithPageSource")
	screenshotService := screenshot.NewService()
	base64Data, pageSource, width, height, err := screenshotService.CaptureWithPageSource(ctx, p.driver)
	if err != nil {
		zap.L().Error("CaptureWithPageSource failed", zap.Error(err))
		// Log error but continue with empty screenshot
		return screenInfo, nil
	}
	zap.L().Info("CaptureWithPageSource completed", zap.Int("width", width), zap.Int("height", height), zap.Int("base64_len", len(base64Data)))

	screenInfo.ScreenshotBase64 = base64Data
	screenInfo.Extras["width"] = width
	screenInfo.Extras["height"] = height
	if pageSource != "" {
		screenInfo.Extras["page_source"] = pageSource
	}

	// Get current app using ADB dumpsys command
	appName, err := p.getCurrentAppADB(ctx)
	if err == nil && appName != "" {
		screenInfo.App = appName
		zap.L().Info("current app detected", zap.String("app", appName))
	} else {
		zap.L().Warn("failed to detect current app", zap.Error(err))
	}

	return screenInfo, nil
}

// ExecuteLowLevelAction forwards to UIRunner with device id injected.
func (p *AndroidPlatform) ExecuteLowLevelAction(ctx context.Context, step uiagent.ActionStep) (uiagent.StepExecResult, error) {
	if step.DeviceID == "" {
		step.DeviceID = p.deviceID
	}
	return p.runner.RunStep(ctx, step)
}

func init() {
	// Registration removed: platform implementations are constructed explicitly
	// by the platform manager to avoid global init-time registration and import cycles.
}

func (p *AndroidPlatform) DeviceID() string {
	return p.deviceID
}

// GetInstalledApps returns a map of app display names to package names
func (p *AndroidPlatform) GetInstalledApps(ctx context.Context) (map[string]string, error) {
	apps := make(map[string]string)

	// Try to get apps via ADB
	cmd := exec.CommandContext(ctx, adb.GetADBPath(), "-s", p.deviceID, "shell", "pm", "list", "packages", "-3")
	output, err := cmd.Output()
	if err != nil {
		// If ADB command fails, return known apps from llm package
		return llm.AppPackages, nil
	}

	// Parse output: package:com.example.app
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package:") {
			pkg := strings.TrimPrefix(line, "package:")
			if pkg == "" {
				continue
			}

			// Try to get app label
			label := p.getAppLabel(ctx, pkg)
			if label != "" {
				apps[label] = pkg
			} else {
				// Use package name as fallback
				apps[pkg] = pkg
			}
		}
	}

	// Merge with known apps from llm package (prioritize known apps)
	for name, pkg := range llm.AppPackages {
		apps[name] = pkg
	}

	return apps, nil
}

// getCurrentAppADB gets the current foreground app package name using ADB dumpsys
func (p *AndroidPlatform) getCurrentAppADB(ctx context.Context) (string, error) {
	// Use bash -c to execute the full command with pipes
	adbPath := adb.GetADBPath()
	cmd := exec.CommandContext(ctx, "bash", "-c", fmt.Sprintf("%s -s %s shell dumpsys window windows | grep -E 'mCurrentFocus|mFocusedApp'", adbPath, p.deviceID))
	output, err := cmd.Output()
	if err != nil {
		zap.L().Debug("dumpsys window command failed, trying activity", zap.Error(err))
		// Fallback: try dumpsys activity
		cmd2 := exec.CommandContext(ctx, "bash", "-c", fmt.Sprintf("%s -s %s shell dumpsys activity activities | grep 'mResumedActivity'", adbPath, p.deviceID))
		output2, err2 := cmd2.Output()
		if err2 != nil {
			return "", fmt.Errorf("both dumpsys commands failed: window=%v, activity=%v", err, err2)
		}
		output = output2
	}

	outputStr := string(output)
	zap.L().Debug("dumpsys output", zap.String("output", strings.TrimSpace(outputStr)))

	// Parse the output to extract package name
	// Look for patterns like: com.tencent.mobileqq or com.huawei.android.launcher
	re := regexp.MustCompile(`(com\.[^}/\s]+)`)
	matches := re.FindStringSubmatch(outputStr)
	if len(matches) >= 2 {
		packageName := matches[1]
		if packageName != "" {
			return packageName, nil
		}
	}

	return "", fmt.Errorf("could not parse package name from dumpsys output")
}

// getAppLabel gets the app label (display name) for a package
func (p *AndroidPlatform) getAppLabel(ctx context.Context, pkg string) string {
	// Try to get label via dumpsys
	cmd := exec.CommandContext(ctx, adb.GetADBPath(), "-s", p.deviceID, "shell", "dumpsys", "package", pkg, "|", "grep", "applicationLabel")
	output, err := cmd.Output()
	if err == nil {
		// Parse label from output
		outputStr := string(output)
		if idx := strings.Index(outputStr, "applicationLabel="); idx >= 0 {
			label := strings.TrimSpace(outputStr[idx+17:])
			if idx2 := strings.Index(label, " "); idx2 > 0 {
				label = label[:idx2]
			}
			if idx2 := strings.Index(label, "\n"); idx2 > 0 {
				label = label[:idx2]
			}
			if label != "" {
				return label
			}
		}
	}

	// Fallback: try to get from llm package
	if name := llm.GetAppName(pkg); name != pkg {
		return name
	}

	// Last resort: use package name
	return pkg
}
