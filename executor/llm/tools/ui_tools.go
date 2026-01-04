package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tmc/langchaingo/tools"
)

// Ensure all tools implement the Tool interface
var (
	_ tools.Tool = (*TapTool)(nil)
	_ tools.Tool = (*SwipeTool)(nil)
	_ tools.Tool = (*TypeTool)(nil)
	_ tools.Tool = (*LaunchTool)(nil)
	_ tools.Tool = (*BackTool)(nil)
	_ tools.Tool = (*HomeTool)(nil)
	_ tools.Tool = (*WaitTool)(nil)
	_ tools.Tool = (*LongPressTool)(nil)
	_ tools.Tool = (*DoubleTapTool)(nil)
	_ tools.Tool = (*FinishTool)(nil)
	_ tools.Tool = (*SkipTool)(nil)
)

// TapTool performs a tap at specified coordinates.
type TapTool struct {
	DeviceID string
	Runner   UIRunner
}

func (t *TapTool) Name() string {
	return "Tap"
}

func (t *TapTool) Description() string {
	return `点击屏幕指定坐标。
输入格式: {"element": [500, 300]} 或 {"x": 500, "y": 300}
坐标系统: 0-999 (左上角为0,0，右下角为999,999)`
}

func (t *TapTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		X       *float64 `json:"x"`
		Y       *float64 `json:"y"`
		Element []int    `json:"element"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	var x, y int
	if params.X != nil && params.Y != nil {
		x, y = int(*params.X), int(*params.Y)
	} else if len(params.Element) >= 2 {
		x, y = params.Element[0], params.Element[1]
	} else {
		return FormatError(fmt.Errorf("missing coordinates: need x,y or element")), nil
	}

	// Convert from 0-1000 to 0-1 if needed
	xNorm, yNorm := normalizeCoordinates(float64(x), float64(y))

	if err := t.Runner.Tap(ctx, int(xNorm*1000), int(yNorm*1000)); err != nil {
		return FormatError(err), nil
	}

	return FormatSuccess(fmt.Sprintf("Tapped at (%d, %d)", x, y)), nil
}

// SwipeTool performs a swipe gesture.
type SwipeTool struct {
	DeviceID string
	Runner   UIRunner
}

func (t *SwipeTool) Name() string {
	return "Swipe"
}

func (t *SwipeTool) Description() string {
	return `滑动屏幕。
输入格式: {"start": [x1, y1], "end": [x2, y2]}
坐标系统: 0-999 (左上角为0,0，右下角为999,999)`
}

func (t *SwipeTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Start []int    `json:"start"`
		End   []int    `json:"end"`
		FromX *float64 `json:"from_x"`
		FromY *float64 `json:"from_y"`
		ToX   *float64 `json:"to_x"`
		ToY   *float64 `json:"to_y"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	var fromX, fromY, toX, toY int
	if len(params.Start) >= 2 && len(params.End) >= 2 {
		fromX, fromY = params.Start[0], params.Start[1]
		toX, toY = params.End[0], params.End[1]
	} else if params.FromX != nil && params.FromY != nil && params.ToX != nil && params.ToY != nil {
		fromX, fromY = int(*params.FromX), int(*params.FromY)
		toX, toY = int(*params.ToX), int(*params.ToY)
	} else {
		return FormatError(fmt.Errorf("missing swipe coordinates")), nil
	}

	if err := t.Runner.Swipe(ctx, fromX, fromY, toX, toY); err != nil {
		return FormatError(err), nil
	}

	return FormatSuccess(fmt.Sprintf("Swiped from (%d, %d) to (%d, %d)", fromX, fromY, toX, toY)), nil
}

// TypeTool inputs text at the current focused element.
type TypeTool struct {
	DeviceID string
	Runner   UIRunner
}

func (t *TypeTool) Name() string {
	return "Type"
}

func (t *TypeTool) Description() string {
	return `在当前输入框输入文本。使用前请确保输入框已被聚焦。
输入格式: {"text": "要输入的内容"}
注意: 输入框中现有的文本会在输入新文本前自动清除。`
}

func (t *TypeTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Text string `json:"text"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	if params.Text == "" {
		return FormatError(fmt.Errorf("text is required")), nil
	}

	if err := t.Runner.Type(ctx, params.Text); err != nil {
		return FormatError(err), nil
	}

	return FormatSuccess(fmt.Sprintf("Typed: %s", params.Text)), nil
}

// LaunchTool launches an application by package name.
type LaunchTool struct {
	DeviceID string
	Runner   UIRunner
}

func (t *LaunchTool) Name() string {
	return "Launch"
}

func (t *LaunchTool) Description() string {
	return `启动应用。比从主屏幕导航更快。
输入格式: {"package": "com.tencent.mobileqq"} 或 {"app": "QQ"}
package: 应用包名
app: 应用名称（将自动解析为包名）`
}

func (t *LaunchTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Package string `json:"package"`
		App     string `json:"app"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	pkg := params.Package
	if pkg == "" && params.App != "" {
		// Try to resolve app name to package name
		pkg = resolveAppPackage(params.App)
	}

	if pkg == "" {
		return FormatError(fmt.Errorf("package or app name is required")), nil
	}

	if err := t.Runner.Launch(ctx, pkg); err != nil {
		return FormatError(err), nil
	}

	return FormatSuccess(fmt.Sprintf("Launched app: %s", pkg)), nil
}

// BackTool presses the back button.
type BackTool struct {
	DeviceID string
	Runner   UIRunner
}

func (t *BackTool) Name() string {
	return "Back"
}

func (t *BackTool) Description() string {
	return `按返回键。用于返回上一个页面或关闭当前对话框。
输入格式: {} (无需参数)`
}

func (t *BackTool) Call(ctx context.Context, input string) (string, error) {
	if err := t.Runner.Back(ctx); err != nil {
		return FormatError(err), nil
	}
	return FormatSuccess("Pressed back button"), nil
}

// HomeTool presses the home button.
type HomeTool struct {
	DeviceID string
	Runner   UIRunner
}

func (t *HomeTool) Name() string {
	return "Home"
}

func (t *HomeTool) Description() string {
	return `返回主屏幕。用于退出当前应用。
输入格式: {} (无需参数)`
}

func (t *HomeTool) Call(ctx context.Context, input string) (string, error) {
	if err := t.Runner.Home(ctx); err != nil {
		return FormatError(err), nil
	}
	return FormatSuccess("Pressed home button"), nil
}

// WaitTool waits for a specified duration.
type WaitTool struct {
	DeviceID string
	Runner   UIRunner
}

func (t *WaitTool) Name() string {
	return "Wait"
}

func (t *WaitTool) Description() string {
	return `等待指定时间。用于等待页面加载。
输入格式: {"duration": "2s"} 或 {"duration_ms": 2000}
duration: 等待时间字符串 (如 "2s", "500ms")
duration_ms: 等待时间（毫秒）`
}

func (t *WaitTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Duration   string `json:"duration"`
		DurationMs *int   `json:"duration_ms"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	var durationMs int
	if params.DurationMs != nil {
		durationMs = *params.DurationMs
	} else if params.Duration != "" {
		d, err := parseDuration(params.Duration)
		if err != nil {
			return FormatError(err), nil
		}
		durationMs = int(d.Milliseconds())
	} else {
		durationMs = 1000 // default 1 second
	}

	if err := t.Runner.Wait(ctx, durationMs); err != nil {
		return FormatError(err), nil
	}

	return FormatSuccess(fmt.Sprintf("Waited %dms", durationMs)), nil
}

// LongPressTool performs a long press at specified coordinates.
type LongPressTool struct {
	DeviceID string
	Runner   UIRunner
}

func (t *LongPressTool) Name() string {
	return "LongPress"
}

func (t *LongPressTool) Description() string {
	return `长按屏幕指定坐标。用于触发上下文菜单或选择文本。
输入格式: {"element": [500, 300]} 或 {"x": 500, "y": 300, "duration": 3000}
坐标系统: 0-999，duration默认3000ms`
}

func (t *LongPressTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		X        *float64 `json:"x"`
		Y        *float64 `json:"y"`
		Element  []int    `json:"element"`
		Duration *int     `json:"duration"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	var x, y int
	if params.X != nil && params.Y != nil {
		x, y = int(*params.X), int(*params.Y)
	} else if len(params.Element) >= 2 {
		x, y = params.Element[0], params.Element[1]
	} else {
		return FormatError(fmt.Errorf("missing coordinates")), nil
	}

	durationMs := 1500
	if params.Duration != nil {
		durationMs = *params.Duration
	}

	if err := t.Runner.LongPress(ctx, x, y, durationMs); err != nil {
		return FormatError(err), nil
	}

	return FormatSuccess(fmt.Sprintf("Long pressed at (%d, %d) for %dms", x, y, durationMs)), nil
}

// DoubleTapTool performs a double tap at specified coordinates.
type DoubleTapTool struct {
	DeviceID string
	Runner   UIRunner
}

func (t *DoubleTapTool) Name() string {
	return "DoubleTap"
}

func (t *DoubleTapTool) Description() string {
	return `双击屏幕指定坐标。用于缩放或选择文本。
输入格式: {"element": [500, 300]} 或 {"x": 500, "y": 300}
坐标系统: 0-999`
}

func (t *DoubleTapTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		X       *float64 `json:"x"`
		Y       *float64 `json:"y"`
		Element []int    `json:"element"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	var x, y int
	if params.X != nil && params.Y != nil {
		x, y = int(*params.X), int(*params.Y)
	} else if len(params.Element) >= 2 {
		x, y = params.Element[0], params.Element[1]
	} else {
		return FormatError(fmt.Errorf("missing coordinates")), nil
	}

	if err := t.Runner.DoubleTap(ctx, x, y); err != nil {
		return FormatError(err), nil
	}

	return FormatSuccess(fmt.Sprintf("Double tapped at (%d, %d)", x, y)), nil
}

// FinishTool marks the task as completed.
type FinishTool struct{}

func (t *FinishTool) Name() string {
	return "Finish"
}

func (t *FinishTool) Description() string {
	return `任务完成时调用。表示任务已完整准确地完成。
输入格式: {"message": "完成说明"}`
}

func (t *FinishTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Message string `json:"message"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	msg := params.Message
	if msg == "" {
		msg = "Task completed"
	}

	return FormatSuccess(fmt.Sprintf("TASK_FINISHED: %s", msg)), nil
}

// SkipTool skips the current step.
type SkipTool struct{}

func (t *SkipTool) Name() string {
	return "Skip"
}

func (t *SkipTool) Description() string {
	return `跳过当前步骤。当步骤目标已经达成或不需要时使用。
输入格式: {"message": "跳过原因"}`
}

func (t *SkipTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Message string `json:"message"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	msg := params.Message
	if msg == "" {
		msg = "Step skipped"
	}

	return FormatSuccess(fmt.Sprintf("STEP_SKIPPED: %s", msg)), nil
}

// Helper functions

// normalizeCoordinates converts coordinates from 0-999 to 0-1 range if needed.
// This is compatible with Phone Agent's coordinate system.
func normalizeCoordinates(x, y float64) (float64, float64) {
	if x > 1.0 || y > 1.0 {
		return x / 999.0, y / 999.0
	}
	return x, y
}

// parseDuration parses a duration string like "2s", "500ms".
func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))

	// Try standard Go duration parsing
	if d, err := time.ParseDuration(s); err == nil {
		return d, nil
	}

	// Try parsing as number (assume seconds)
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return time.Duration(v * float64(time.Second)), nil
	}

	// Try parsing with " seconds" suffix
	s = strings.TrimSuffix(s, " seconds")
	s = strings.TrimSuffix(s, " second")
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return time.Duration(v * float64(time.Second)), nil
	}

	return 0, fmt.Errorf("invalid duration format: %s", s)
}

// resolveAppPackage resolves an app name to its package name.
// This is a simple mapping; can be extended or use external config.
func resolveAppPackage(appName string) string {
	// Common app mappings
	apps := map[string]string{
		"qq":     "com.tencent.mobileqq",
		"微信":     "com.tencent.mm",
		"wechat": "com.tencent.mm",
		"抖音":     "com.ss.android.ugc.aweme",
		"tiktok": "com.ss.android.ugc.aweme",
		"淘宝":     "com.taobao.taobao",
		"支付宝":    "com.eg.android.AlipayGphone",
		"alipay": "com.eg.android.AlipayGphone",
		"京东":     "com.jingdong.app.mall",
		"美团":     "com.sankuai.meituan",
		"饿了么":    "me.ele",
		"百度":     "com.baidu.searchbox",
		"高德地图":   "com.autonavi.minimap",
		"滴滴出行":   "com.sdu.didi.psnger",
	}

	// Normalize input
	name := strings.ToLower(strings.TrimSpace(appName))

	if pkg, ok := apps[name]; ok {
		return pkg
	}

	// If not found, return as-is (might be a package name already)
	return appName
}

// CreateUITools creates all UI operation tools for a device.
func CreateUITools(deviceID string, runner UIRunner) []tools.Tool {
	return []tools.Tool{
		&TapTool{DeviceID: deviceID, Runner: runner},
		&SwipeTool{DeviceID: deviceID, Runner: runner},
		&TypeTool{DeviceID: deviceID, Runner: runner},
		&LaunchTool{DeviceID: deviceID, Runner: runner},
		&BackTool{DeviceID: deviceID, Runner: runner},
		&HomeTool{DeviceID: deviceID, Runner: runner},
		&WaitTool{DeviceID: deviceID, Runner: runner},
		&LongPressTool{DeviceID: deviceID, Runner: runner},
		&DoubleTapTool{DeviceID: deviceID, Runner: runner},
		&FinishTool{},
		&SkipTool{},
	}
}
