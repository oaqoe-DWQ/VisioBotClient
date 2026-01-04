package runner

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lingcetech/visiobotclient/executor/uiagent"
	"github.com/lingcetech/visiobotclient/executor/uiagent/adb"
	"go.uber.org/zap"
)

// ADBRunner executes actions directly using ADB commands.
type ADBRunner struct {
	deviceID string
}

// NewADBRunner creates a new ADBRunner instance.
// It initializes the ADB keyboard for the device (IME will be restored on program exit).
func NewADBRunner(deviceID string) *ADBRunner {
	// Initialize ADB keyboard for this device - restoration handled by IME manager on program exit
	if err := adb.GetIMEManager().InitDevice(deviceID); err != nil {
		zap.L().Warn("failed to initialize ADB keyboard", zap.String("device_id", deviceID), zap.Error(err))
	}
	return &ADBRunner{deviceID: deviceID}
}

// RunStep executes a single action step using ADB commands.
func (r *ADBRunner) RunStep(ctx context.Context, step uiagent.ActionStep) (uiagent.StepExecResult, error) {
	start := time.Now()
	result := uiagent.StepExecResult{StartedAt: start}

	// Log step execution start
	zap.L().Info("ADB runner executing step",
		zap.String("device_id", r.deviceID),
		zap.String("action", step.Name),
		zap.Any("params", step.Params),
	)

	var err error
	var cmdStr, output string
	switch strings.ToLower(step.Name) {
	case "tap":
		// Check if selector is provided
		if selector, ok := step.Params["selector"].(map[string]interface{}); ok {
			// Use uiautomator dump to find element by selector
			x, y, coordErr := adb.FindElementBySelector(selector, r.deviceID)
			if coordErr != nil {
				result.Error = fmt.Sprintf("selector lookup failed: %v", coordErr)
				result.EndedAt = time.Now()
				return result, coordErr
			}
			cmdStr, output, err = adb.Tap(x, y, r.deviceID)
		} else {
			// Use coordinates directly
			x, y, coordErr := getCoordinates(step.Params)
			if coordErr != nil {
				result.Error = coordErr.Error()
				result.EndedAt = time.Now()
				return result, coordErr
			}
			cmdStr, output, err = adb.Tap(x, y, r.deviceID)
		}
	case "doubletap", "double_tap":
		x, y, coordErr := getCoordinates(step.Params)
		if coordErr != nil {
			result.Error = coordErr.Error()
			result.EndedAt = time.Now()
			return result, coordErr
		}
		cmdStr, output, err = adb.DoubleTap(x, y, r.deviceID)
	case "longpress", "long_press":
		x, y, coordErr := getCoordinates(step.Params)
		if coordErr != nil {
			result.Error = coordErr.Error()
			result.EndedAt = time.Now()
			return result, coordErr
		}
		durationMs := 3000
		if d, ok := step.Params["duration_ms"].(float64); ok {
			durationMs = int(d)
		} else if d, ok := step.Params["duration_ms"].(int); ok {
			durationMs = d
		}
		cmdStr, output, err = adb.LongPress(x, y, durationMs, r.deviceID)
	case "swipe":
		fromX, fromY, toX, toY, coordErr := getSwipeCoordinates(step.Params)
		if coordErr != nil {
			result.Error = coordErr.Error()
			result.EndedAt = time.Now()
			return result, coordErr
		}
		cmdStr, output, err = adb.Swipe(fromX, fromY, toX, toY, r.deviceID)
	case "type", "input", "type_name":
		text, ok := step.Params["text"].(string)
		if !ok || text == "" {
			result.Error = "type/input requires text"
			result.EndedAt = time.Now()
			return result, fmt.Errorf("type/input requires text")
		}
		// Clear existing text
		_ = adb.ClearText(r.deviceID)
		// Type new text (ADB keyboard is managed by IME manager)
		err = adb.TypeText(text, r.deviceID)
		// Store command in a format that replay_runner can recognize and handle properly
		cmdStr = fmt.Sprintf("shell input text %s", text)
	case "launch":
		pkg, ok := step.Params["package"].(string)
		if !ok || pkg == "" {
			result.Error = "launch requires package"
			result.EndedAt = time.Now()
			return result, fmt.Errorf("launch requires package")
		}
		cmdStr, output, err = adb.LaunchApp(pkg, r.deviceID)
	case "back":
		cmdStr, output, err = adb.Back(r.deviceID)
	case "home":
		cmdStr, output, err = adb.Home(r.deviceID)
	case "wait", "sleep":
		durationMs := 1000
		if d, ok := step.Params["duration_ms"].(float64); ok {
			durationMs = int(d)
		} else if d, ok := step.Params["duration_ms"].(int); ok {
			durationMs = d
		}
		time.Sleep(time.Duration(durationMs) * time.Millisecond)
	case "exit_app", "close_app", "force_stop":
		// Get package name from params or detect current app
		pkg, ok := step.Params["package"].(string)
		if !ok || pkg == "" {
			// Auto-detect current foreground app
			detectedPkg, detectErr := adb.GetCurrentApp(r.deviceID)
			if detectErr != nil {
				result.Error = fmt.Sprintf("failed to detect current app: %v", detectErr)
				result.EndedAt = time.Now()
				return result, detectErr
			}
			pkg = detectedPkg
		}
		cmdStr, output, err = adb.ForceStopApp(pkg, r.deviceID)
		if result.Output == nil {
			result.Output = make(map[string]interface{})
		}
		result.Output["stopped_package"] = pkg
	case "skip":
		// Skip action doesn't execute anything
		result.Success = true
		result.EndedAt = time.Now()
		return result, nil
	case "done", "finish":
		// Finish action doesn't execute anything
		result.Success = true
		result.EndedAt = time.Now()
		return result, nil
	default:
		result.Error = fmt.Sprintf("unsupported action for ADB runner: %s", step.Name)
		result.EndedAt = time.Now()
		return result, fmt.Errorf("unsupported action for ADB runner: %s", step.Name)
	}

	result.EndedAt = time.Now()
	result.Success = err == nil

	// Initialize Output map if nil
	if result.Output == nil {
		result.Output = make(map[string]interface{})
	}
	// Store ADB command and output
	if cmdStr != "" {
		result.Output["adb_command"] = cmdStr
		// Also print the full command for debugging.
		zap.L().Info("ADB command",
			zap.String("device_id", r.deviceID),
			zap.String("action", step.Name),
			zap.String("adb_command", cmdStr),
		)
	}
	if output != "" {
		result.Output["adb_output"] = output
		// Also print the full output for debugging.
		zap.L().Info("ADB output",
			zap.String("device_id", r.deviceID),
			zap.String("action", step.Name),
			zap.String("adb_output", output),
		)
	}

	if err != nil {
		result.Error = err.Error()
		zap.L().Error("ADB step execution failed",
			zap.String("device_id", r.deviceID),
			zap.String("action", step.Name),
			zap.Any("params", step.Params),
			zap.String("adb_command", cmdStr),
			zap.String("adb_output", output),
			zap.Error(err),
			zap.Duration("duration", result.EndedAt.Sub(start)),
		)
	} else {
		zap.L().Info("ADB step execution succeeded",
			zap.String("device_id", r.deviceID),
			zap.String("action", step.Name),
			zap.Duration("duration", result.EndedAt.Sub(start)),
		)
	}
	return result, err
}

// RunCase is not supported for ADB runner (no test case format).
func (r *ADBRunner) RunCase(ctx context.Context, casePath string) (*uiagent.RunLog, error) {
	return nil, fmt.Errorf("ADB runner does not support running test cases")
}

// ExportCase is not supported for ADB runner (no test case format).
func (r *ADBRunner) ExportCase(ctx context.Context, log uiagent.RunLog, targetPath string) error {
	// ADB runner doesn't export test cases, but we can log the actions
	zap.L().Info("ADB runner does not export test cases",
		zap.String("task", log.Task),
		zap.String("target_path", targetPath),
		zap.Int("steps", len(log.Steps)),
	)
	return fmt.Errorf("ADB runner does not support exporting test cases")
}

// getCoordinates extracts x, y coordinates from params.
func getCoordinates(params map[string]interface{}) (float64, float64, error) {
	// Try x, y directly
	if x, ok := toFloatADB(params["x"]); ok {
		if y, ok2 := toFloatADB(params["y"]); ok2 {
			return x, y, nil
		}
	}

	// Try element array (phone_agent format)
	if element, ok := params["element"].([]interface{}); ok && len(element) >= 2 {
		if x, ok1 := toFloatADB(element[0]); ok1 {
			if y, ok2 := toFloatADB(element[1]); ok2 {
				// Convert from 0-1000 to 0-1 if needed
				if x > 1.0 || y > 1.0 {
					return x / 1000.0, y / 1000.0, nil
				}
				return x, y, nil
			}
		}
	}

	// Try element string format [x,y]
	if elementStr, ok := params["element"].(string); ok && elementStr != "" {
		// Parse [x,y] format
		if strings.HasPrefix(elementStr, "[") && strings.HasSuffix(elementStr, "]") {
			coords := strings.Trim(elementStr, "[]")
			coordParts := strings.Split(coords, ",")
			if len(coordParts) >= 2 {
				if x, err := strconv.ParseFloat(strings.TrimSpace(coordParts[0]), 64); err == nil {
					if y, err := strconv.ParseFloat(strings.TrimSpace(coordParts[1]), 64); err == nil {
						// Convert from 0-1000 to 0-1 if needed
						if x > 1.0 || y > 1.0 {
							return x / 1000.0, y / 1000.0, nil
						}
						return x, y, nil
					}
				}
			}
		}
	}

	// Try bounds string
	if bounds, ok := params["bounds"].(string); ok && bounds != "" {
		// Parse bounds format: [x1,y1][x2,y2] or [x1,y1,x2,y2]
		re := regexp.MustCompile(`\[(\d+),(\d+)\](?:\[(\d+),(\d+)\])?`)
		matches := re.FindStringSubmatch(bounds)
		if len(matches) >= 5 && matches[3] != "" && matches[4] != "" {
			x1, _ := strconv.ParseFloat(matches[1], 64)
			y1, _ := strconv.ParseFloat(matches[2], 64)
			x2, _ := strconv.ParseFloat(matches[3], 64)
			y2, _ := strconv.ParseFloat(matches[4], 64)
			// Calculate center point
			centerX := (x1 + x2) / 2.0
			centerY := (y1 + y2) / 2.0
			// Convert from absolute to relative if needed (assume screen is at least 1000px)
			if centerX > 1.0 || centerY > 1.0 {
				// Assume 0-1000 coordinate system, convert to 0-1
				return centerX / 1000.0, centerY / 1000.0, nil
			}
			return centerX, centerY, nil
		}
	}

	return 0, 0, fmt.Errorf("missing coordinates: need x,y or element or bounds")
}

// getSwipeCoordinates extracts swipe coordinates from params.
func getSwipeCoordinates(params map[string]interface{}) (float64, float64, float64, float64, error) {
	// Try start/end format (phone_agent format)
	if start, ok := params["start"].([]interface{}); ok && len(start) >= 2 {
		if end, ok2 := params["end"].([]interface{}); ok2 && len(end) >= 2 {
			fromX, ok1 := toFloatADB(start[0])
			fromY, ok2 := toFloatADB(start[1])
			toX, ok3 := toFloatADB(end[0])
			toY, ok4 := toFloatADB(end[1])
			if ok1 && ok2 && ok3 && ok4 {
				// Convert from 0-1000 to 0-1 if needed
				if fromX > 1.0 || fromY > 1.0 || toX > 1.0 || toY > 1.0 {
					return fromX / 1000.0, fromY / 1000.0, toX / 1000.0, toY / 1000.0, nil
				}
				return fromX, fromY, toX, toY, nil
			}
		}
	}

	// Try from_x/from_y/to_x/to_y format
	fromX, ok1 := toFloatADB(params["from_x"])
	fromY, ok2 := toFloatADB(params["from_y"])
	toX, ok3 := toFloatADB(params["to_x"])
	toY, ok4 := toFloatADB(params["to_y"])
	if ok1 && ok2 && ok3 && ok4 {
		return fromX, fromY, toX, toY, nil
	}

	return 0, 0, 0, 0, fmt.Errorf("missing swipe coordinates: need start/end or from_x/from_y/to_x/to_y")
}

// toFloat converts various numeric types to float64.
func toFloatADB(v interface{}) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case int32:
		return float64(t), true
	}
	return 0, false
}
