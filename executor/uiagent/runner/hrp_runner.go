package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lingcetech/lingce/httprunner/hrp"
	"github.com/lingcetech/lingce/httprunner/uixt/option"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/lingcetech/visiobotclient/executor/uiagent"
)

// HRPRunner maps ActionStep to httprunner mobile steps and executes them.
type HRPRunner struct{}

func NewHRPRunner() *HRPRunner {
	return &HRPRunner{}
}

// RunStep builds a single-step httprunner testcase and executes it.
func (r *HRPRunner) RunStep(ctx context.Context, step uiagent.ActionStep) (uiagent.StepExecResult, error) {
	start := time.Now()
	result := uiagent.StepExecResult{StartedAt: start}

	hrpStep, err := r.buildMobileStep(step)
	if err != nil {
		result.Error = err.Error()
		result.EndedAt = time.Now()
		return result, err
	}

	tc := &hrp.TestCase{
		Config: hrp.NewConfig("ui_step").
			SetCaseTimeout(float32(step.Timeout.Seconds())).
			SetAndroid(option.WithSerialNumber(step.DeviceID)).
			SetAntiRisk(false),
		TestSteps: []hrp.IStep{hrpStep},
	}

	runErr := hrp.NewRunner(nil).
		SetFailfast(true).
		SetSaveTests(false).
		Run(tc)

	result.EndedAt = time.Now()
	result.Success = runErr == nil
	if runErr != nil {
		result.Error = runErr.Error()
	}
	return result, runErr
}

// RunCase loads and runs a persisted httprunner testcase.
func (r *HRPRunner) RunCase(ctx context.Context, casePath string) (*uiagent.RunLog, error) {
	start := time.Now()
	tcPath := hrp.TestCasePath(casePath)
	err := hrp.NewRunner(nil).SetFailfast(true).Run(&tcPath)

	logEntry := &uiagent.RunLog{
		Task:     filepath.Base(casePath),
		DeviceID: "",
		Steps:    nil, // detailed step logs require callback; omitted for now
		Variables: map[string]interface{}{
			"case_path": casePath,
		},
	}
	if err != nil {
		return logEntry, err
	}
	logEntry.Variables["duration_ms"] = time.Since(start).Milliseconds()
	return logEntry, nil
}

// ExportCase writes a RunLog to a standard httprunner testcase file.
func (r *HRPRunner) ExportCase(ctx context.Context, logData uiagent.RunLog, targetPath string) error {
	tc, err := r.buildCaseFromLog(logData)
	if err != nil {
		return err
	}

	if targetPath == "" {
		targetPath = filepath.Join(defaultCaseDir(), fmt.Sprintf("%s.yml", safeName(logData.Task)))
	}

	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}

	switch filepath.Ext(targetPath) {
	case ".yaml", ".yml":
		if err := tc.Dump2YAML(targetPath); err != nil {
			return err
		}
	case ".json":
		if err := tc.Dump2JSON(targetPath); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported export extension: %s", filepath.Ext(targetPath))
	}

	// persist metadata to DB if available
	if global.DB != nil {
		format := strings.TrimPrefix(filepath.Ext(targetPath), ".")
		metrics := map[string]interface{}{
			"steps":       len(logData.Steps),
			"success":     true,
			"duration_ms": durationFromLog(logData),
		}
		runMetrics, _ := json.Marshal(metrics)
		_ = global.DB.Create(&model.UICase{
			Name:       safeName(logData.Task),
			Format:     format,
			DeviceID:   logData.DeviceID,
			RunMetrics: runMetrics,
		}).Error
	}

	return nil
}

func (r *HRPRunner) buildCaseFromLog(logData uiagent.RunLog) (*hrp.TestCase, error) {
	steps := make([]hrp.IStep, 0, len(logData.Steps))
	for _, s := range logData.Steps {
		hrpStep, err := r.buildMobileStep(s.Action)
		if err != nil {
			return nil, err
		}
		steps = append(steps, hrpStep)
	}

	config := hrp.NewConfig(firstNonEmpty(logData.Task, "ui_case")).
		SetAndroid(option.WithSerialNumber(firstNonEmpty(logData.DeviceID))).
		SetCaseTimeout(600).
		SetAntiRisk(false)

	return &hrp.TestCase{
		Config:    config,
		TestSteps: steps,
	}, nil
}

func defaultCaseDir() string {
	root := "./data"
	if global.Config != nil && global.Config.Storage.Root != "" {
		root = global.Config.Storage.Root
	}
	return filepath.Join(root, "ui_cases")
}

func safeName(name string) string {
	if strings.TrimSpace(name) == "" {
		return fmt.Sprintf("case_%d", time.Now().Unix())
	}
	s := strings.ToLower(name)
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "/", "_")
	s = strings.ReplaceAll(s, "\\", "_")
	return s
}

func durationFromLog(log uiagent.RunLog) int64 {
	if len(log.Steps) == 0 {
		return 0
	}
	start := log.Steps[0].Result.StartedAt
	end := log.Steps[len(log.Steps)-1].Result.EndedAt
	if end.IsZero() {
		end = time.Now()
	}
	if start.IsZero() {
		return 0
	}
	return end.Sub(start).Milliseconds()
}

func (r *HRPRunner) buildMobileStep(step uiagent.ActionStep) (*hrp.StepMobile, error) {
	mobile := &hrp.StepMobile{Android: &hrp.MobileUI{}}
	if step.DeviceID != "" {
		mobile.Serial(step.DeviceID)
	}

	opts := r.driverOptions(step.DriverType)

	switch strings.ToLower(step.Name) {
	case "tap":
		// 强制使用 UIA2 驱动，避免 ADB 层级 dump 卡住（如查找“搜索”超时）
		opts = append(opts, option.WithUIA2Driver())

		// Check if selector is provided (element location)
		if selector, ok := step.Params["selector"].(map[string]interface{}); ok {
			selectorType, _ := selector["type"].(string)
			selectorValue, _ := selector["value"].(string)

			// Build selector string for TapBySelector
			var selectorStr string
			switch strings.ToLower(selectorType) {
			case "text":
				selectorStr = selectorValue // TapBySelector can handle plain text
			case "id", "resource-id", "resource_id":
				selectorStr = fmt.Sprintf("resource-id=%s", selectorValue)
			case "xpath":
				selectorStr = selectorValue // XPath can be used directly
			case "description", "content-desc", "content_desc":
				selectorStr = fmt.Sprintf("content-desc=%s", selectorValue)
			default:
				// Fallback to coordinates if selector type is unknown
				x, y, err := getFloat(step.Params, "x", "y")
				if err != nil {
					return nil, fmt.Errorf("invalid selector or coordinates: %v", err)
				}
				mobile.TapXY(x, y, opts...)
				break
			}

			if selectorStr != "" {
				mobile.TapBySelector(selectorStr, opts...)
			}
		} else {
			// Use coordinates
			x, y, err := getFloat(step.Params, "x", "y")
			if err != nil {
				return nil, err
			}
			mobile.TapXY(x, y, opts...)
		}
	case "doubletap", "double_tap":
		x, y, err := getFloat(step.Params, "x", "y")
		if err != nil {
			return nil, err
		}
		mobile.DoubleTapXY(x, y, opts...)
	case "longpress", "long_press":
		x, y, err := getFloat(step.Params, "x", "y")
		if err != nil {
			return nil, err
		}
		durationMs := getFloatDefault(step.Params, 1500, "duration_ms")
		mobile.TapXY(x, y, append(opts, option.WithPressDuration(durationMs/1000.0))...)
	case "swipe":
		sx, sy, err := getFloat(step.Params, "from_x", "from_y")
		if err != nil {
			return nil, err
		}
		ex, ey, err := getFloat(step.Params, "to_x", "to_y")
		if err != nil {
			return nil, err
		}
		mobile.Swipe(sx, sy, ex, ey, opts...)
	case "type", "input":
		text, ok := step.Params["text"].(string)
		if !ok || text == "" {
			return nil, fmt.Errorf("type/input requires text")
		}
		mobile.Input(text, opts...)
	case "type_name":
		// Type_Name is for entering person names, same as Type
		text, ok := step.Params["text"].(string)
		if !ok || text == "" {
			return nil, fmt.Errorf("type_name requires text")
		}
		mobile.Input(text, opts...)
	case "launch":
		pkg, ok := step.Params["package"].(string)
		if !ok || pkg == "" {
			return nil, fmt.Errorf("launch requires package")
		}
		mobile.AppLaunch(pkg)
	case "back":
		mobile.Back()
	case "home":
		mobile.Home()
	case "wait", "sleep":
		ms := getFloatDefault(step.Params, 1000, "duration_ms")
		mobile.SleepMS(int64(ms))
	case "screenshot":
		mobile.ScreenShot()
	case "adbcommand", "adb_command":
		// ADB command execution - execute via shell command
		cmd, ok := step.Params["command"].(string)
		if !ok || cmd == "" {
			return nil, fmt.Errorf("adb_command requires command string")
		}
		// Execute adb shell command directly
		// Note: This requires direct adb access, which may not be available in hrp runner
		// For now, we'll use a workaround by executing via shell
		// The actual execution should be handled at a higher level (e.g., in callback_agent)
		// Here we just build the step structure
		// The execution will be handled in callback_agent with direct adb access
		mobile.SleepMS(100) // Placeholder - actual execution happens elsewhere
	case "done", "finish":
		// no-op but valid; mark finished upstream
	default:
		return nil, fmt.Errorf("unsupported action for hrp runner: %s", step.Name)
	}

	return mobile, nil
}

func (r *HRPRunner) driverOptions(driver string) []option.ActionOption {
	switch strings.ToLower(driver) {
	case "adb":
		return []option.ActionOption{option.WithADBDriver()}
	case "uia2":
		return []option.ActionOption{option.WithUIA2Driver()}
	default:
		return nil
	}
}

func getFloat(params map[string]interface{}, keys ...string) (float64, float64, error) {
	if len(keys) != 2 {
		return 0, 0, fmt.Errorf("invalid float keys")
	}
	a, ok1 := toFloat(params[keys[0]])
	b, ok2 := toFloat(params[keys[1]])
	if !ok1 || !ok2 {
		return 0, 0, fmt.Errorf("missing required params: %s,%s", keys[0], keys[1])
	}
	return a, b, nil
}

func getFloatDefault(params map[string]interface{}, def float64, key string) float64 {
	if v, ok := toFloat(params[key]); ok {
		return v
	}
	return def
}

func toFloat(v interface{}) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case jsonNumber:
		val, err := t.Float64()
		return val, err == nil
	}
	return 0, false
}

type jsonNumber interface {
	Float64() (float64, error)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
