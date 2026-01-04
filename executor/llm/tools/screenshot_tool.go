package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tmc/langchaingo/tools"
)

// Ensure ScreenshotTool implements the Tool interface
var _ tools.Tool = (*ScreenshotTool)(nil)

// ScreenshotTool captures the current screen state.
type ScreenshotTool struct {
	DeviceID string
	Platform Platform
}

func (t *ScreenshotTool) Name() string {
	return "Screenshot"
}

func (t *ScreenshotTool) Description() string {
	return `获取当前屏幕截图和页面元素信息。
输入格式: {} (无需参数)
返回: 当前屏幕状态，包括截图和页面元素XML`
}

func (t *ScreenshotTool) Call(ctx context.Context, input string) (string, error) {
	if t.Platform == nil {
		return FormatError(fmt.Errorf("platform not configured")), nil
	}

	state, err := t.Platform.CaptureState(ctx)
	if err != nil {
		return FormatError(fmt.Errorf("failed to capture screen: %w", err)), nil
	}

	// Build response with screen info
	response := map[string]interface{}{
		"app":         state.App,
		"has_image":   state.ScreenshotBase64 != "",
		"page_source": truncateString(state.PageSource, 2000), // Truncate for token limit
	}

	// Add extras if available
	if state.Extras != nil {
		for k, v := range state.Extras {
			if k != "page_source" && k != "screenshot" { // Skip duplicates
				response[k] = v
			}
		}
	}

	data, err := json.Marshal(response)
	if err != nil {
		return FormatError(err), nil
	}

	return FormatSuccess(fmt.Sprintf("Screen captured: %s", string(data))), nil
}

// truncateString truncates a string to the specified max length.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

// CreateScreenshotTool creates a screenshot tool for a device.
func CreateScreenshotTool(deviceID string, platform Platform) tools.Tool {
	return &ScreenshotTool{
		DeviceID: deviceID,
		Platform: platform,
	}
}
