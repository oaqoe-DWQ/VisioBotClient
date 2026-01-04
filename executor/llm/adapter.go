package llm

import (
	"context"
	"fmt"

	"github.com/lingcetech/visiobotclient/executor/llm/tools"
	"github.com/lingcetech/visiobotclient/executor/uiagent"
)

// AgentAdapter adapts LangChainAgent to the existing uiagent interface.
// This allows the new langchaingo-based agent to be used with existing service layer.
type AgentAdapter struct {
	agent *LangChainAgent
}

// NewAgentAdapter creates an adapter wrapping a LangChainAgent.
func NewAgentAdapter(cfg AgentConfig, runner tools.UIRunner, platform tools.Platform) (*AgentAdapter, error) {
	agent, err := NewLangChainAgent(cfg, runner, platform)
	if err != nil {
		return nil, err
	}
	return &AgentAdapter{agent: agent}, nil
}

// Run executes the full task and returns result compatible with existing interface.
func (a *AgentAdapter) Run(ctx context.Context, task string) (*uiagent.StepResult, error) {
	result, err := a.agent.Run(ctx, task)
	if result == nil {
		return nil, err
	}
	return a.convertResult(result), err
}

// Step executes a single step and returns result compatible with existing interface.
func (a *AgentAdapter) Step(ctx context.Context, task string) (*uiagent.StepResult, error) {
	result, err := a.agent.Step(ctx, task)
	if result == nil {
		return nil, err
	}
	return a.convertResult(result), err
}

// GetInternalAgent returns the underlying LangChainAgent.
func (a *AgentAdapter) GetInternalAgent() *LangChainAgent {
	return a.agent
}

// convertResult converts internal StepResult to uiagent.StepResult.
func (a *AgentAdapter) convertResult(r *StepResult) *uiagent.StepResult {
	if r == nil {
		return nil
	}

	var parsedAction *uiagent.ParsedAction
	if r.Action != nil {
		parsedAction = &uiagent.ParsedAction{
			Name: r.Action.Name,
			Args: r.Action.Args,
			Raw:  r.Action.Raw,
		}
	}

	result := &uiagent.StepResult{
		Success:  r.Success,
		Finished: r.Finished,
		Thinking: r.Thinking,
		Message:  r.Message,
		Action:   parsedAction,
	}

	if r.Err != nil {
		result.Err = r.Err
	}

	// Convert log
	agentLog := a.agent.GetLog()
	if agentLog != nil {
		result.Log = a.convertLog(agentLog)
	}

	return result
}

// PlanTask delegates to the underlying agent
func (a *AgentAdapter) PlanTask(ctx context.Context, task string) (*PlanTaskResult, error) {
	return a.agent.PlanTask(ctx, task)
}

// PlanStepActions delegates to the underlying agent
func (a *AgentAdapter) PlanStepActions(ctx context.Context, step string) (*PlanStepActionsResult, error) {
	return a.agent.PlanStepActions(ctx, step)
}

// Reset delegates to the underlying agent
func (a *AgentAdapter) Reset() {
	a.agent.Reset()
}

// GetLog delegates to the underlying agent
func (a *AgentAdapter) GetLog() *RunLog {
	return a.agent.GetLog()
}

// SetTaskID delegates to the underlying agent
func (a *AgentAdapter) SetTaskID(taskID string) {
	a.agent.SetTaskID(taskID)
}

// GetPlanSteps delegates to the underlying agent
func (a *AgentAdapter) GetPlanSteps() []string {
	return a.agent.GetPlanSteps()
}

// SetPlanSteps delegates to the underlying agent
func (a *AgentAdapter) SetPlanSteps(steps []string) {
	a.agent.SetPlanSteps(steps)
}

// ExecuteCleanupSteps delegates to the underlying agent
func (a *AgentAdapter) ExecuteCleanupSteps(ctx context.Context) {
	a.agent.ExecuteCleanupSteps(ctx)
}

// convertLog converts internal RunLog to uiagent.RunLog.
func (a *AgentAdapter) convertLog(log *RunLog) *uiagent.RunLog {
	if log == nil {
		return nil
	}

	runLog := &uiagent.RunLog{
		Task:      log.Task,
		DeviceID:  log.DeviceID,
		Variables: log.Variables,
		Steps:     make([]uiagent.StepExecution, 0, len(log.Steps)),
	}

	for _, step := range log.Steps {
		// Preserve available execution output (e.g., adb_command) and error info when converting logs.
		action := uiagent.ActionStep{
			Name: step.Action,
		}

		// If the step execution produced action params in output, surface them as Action.Params
		// so downstream exporters or UI can show more context.
		if step.Result.Output != nil {
			if ap, ok := step.Result.Output["action_params"].(map[string]interface{}); ok {
				action.Params = ap
			}
		}

		result := uiagent.StepExecResult{
			Success:   step.Result.Success,
			Error:     step.Result.Error,
			StartedAt: step.Result.StartedAt,
			EndedAt:   step.Result.EndedAt,
			Output:    step.Result.Output, // preserve adb_command / adb_output etc.
		}

		runLog.Steps = append(runLog.Steps, uiagent.StepExecution{
			Index:  step.Index,
			Action: action,
			Result: result,
		})
	}

	return runLog
}

// PlatformCapturer is the interface for platforms that can capture screen state.
type PlatformCapturer interface {
	CaptureState(ctx context.Context) (uiagent.ScreenInfo, error)
}

// PlatformWithApps is an optional interface for platforms that can list installed apps.
type PlatformWithApps interface {
	GetInstalledApps(ctx context.Context) (map[string]string, error)
}

// PlatformAdapter adapts existing platform to tools.Platform interface.
type PlatformAdapter struct {
	platform PlatformCapturer
	deviceID string
}

// NewPlatformAdapter creates a platform adapter.
func NewPlatformAdapter(p PlatformCapturer) *PlatformAdapter {
	return &PlatformAdapter{platform: p}
}

// SetDeviceID sets the device ID for the platform.
func (p *PlatformAdapter) SetDeviceID(deviceID string) {
	p.deviceID = deviceID
}

// CaptureState captures the current screen state.
func (p *PlatformAdapter) CaptureState(ctx context.Context) (*tools.ScreenState, error) {
	info, err := p.platform.CaptureState(ctx)
	if err != nil {
		return nil, err
	}

	state := &tools.ScreenState{
		App:              info.App,
		ScreenshotBase64: info.ScreenshotBase64,
	}

	// Extract page source from extras
	if info.Extras != nil {
		if ps, ok := info.Extras["page_source"].(string); ok {
			state.PageSource = ps
		}
		state.Extras = info.Extras
	}

	return state, nil
}

// DeviceID returns the device identifier.
func (p *PlatformAdapter) DeviceID() string {
	return p.deviceID
}

// GetInstalledApps returns a map of app name to package name.
func (p *PlatformAdapter) GetInstalledApps(ctx context.Context) (map[string]string, error) {
	if pa, ok := p.platform.(PlatformWithApps); ok {
		return pa.GetInstalledApps(ctx)
	}
	return nil, nil // Return empty if not supported
}

// StepRunner is the interface for runners that execute ActionSteps.
type StepRunner interface {
	RunStep(ctx context.Context, step uiagent.ActionStep) (uiagent.StepExecResult, error)
}

// RunnerAdapter adapts existing UIRunner (RunStep-based) to tools.UIRunner interface.
type RunnerAdapter struct {
	runner     StepRunner
	deviceID   string
	lastOutput map[string]interface{}
}

// NewRunnerAdapter creates a runner adapter.
func NewRunnerAdapter(r StepRunner) *RunnerAdapter {
	return &RunnerAdapter{runner: r}
}

// SetDeviceID sets the device ID for the runner.
func (r *RunnerAdapter) SetDeviceID(deviceID string) {
	r.deviceID = deviceID
}

// runAction is a helper to execute an action via RunStep.
func (r *RunnerAdapter) runAction(ctx context.Context, name string, params map[string]interface{}) error {
	// reset last output before each action
	r.lastOutput = nil
	step := uiagent.ActionStep{
		Name:     name,
		Params:   params,
		DeviceID: r.deviceID,
	}
	result, err := r.runner.RunStep(ctx, step)
	if err != nil {
		return err
	}
	// capture output (e.g., adb_command/adb_output) for callers
	if result.Output != nil {
		r.lastOutput = result.Output
	}
	if !result.Success {
		if result.Error != "" {
			return fmt.Errorf("%s failed: %s", name, result.Error)
		}
		return fmt.Errorf("%s failed", name)
	}
	return nil
}

// Tap implements tools.UIRunner
func (r *RunnerAdapter) Tap(ctx context.Context, x, y int) error {
	return r.runAction(ctx, "tap", map[string]interface{}{
		"x": float64(x),
		"y": float64(y),
	})
}

// Swipe implements tools.UIRunner
func (r *RunnerAdapter) Swipe(ctx context.Context, startX, startY, endX, endY int) error {
	return r.runAction(ctx, "swipe", map[string]interface{}{
		"from_x": float64(startX),
		"from_y": float64(startY),
		"to_x":   float64(endX),
		"to_y":   float64(endY),
	})
}

// Type implements tools.UIRunner
func (r *RunnerAdapter) Type(ctx context.Context, text string) error {
	return r.runAction(ctx, "type", map[string]interface{}{
		"text": text,
	})
}

// Launch implements tools.UIRunner
func (r *RunnerAdapter) Launch(ctx context.Context, packageName string) error {
	return r.runAction(ctx, "launch", map[string]interface{}{
		"package": packageName,
	})
}

// Back implements tools.UIRunner
func (r *RunnerAdapter) Back(ctx context.Context) error {
	return r.runAction(ctx, "back", nil)
}

// Home implements tools.UIRunner
func (r *RunnerAdapter) Home(ctx context.Context) error {
	return r.runAction(ctx, "home", nil)
}

// Wait implements tools.UIRunner
func (r *RunnerAdapter) Wait(ctx context.Context, durationMs int) error {
	return r.runAction(ctx, "wait", map[string]interface{}{
		"duration_ms": durationMs,
	})
}

// LongPress implements tools.UIRunner
func (r *RunnerAdapter) LongPress(ctx context.Context, x, y int, durationMs int) error {
	return r.runAction(ctx, "longpress", map[string]interface{}{
		"x":           float64(x),
		"y":           float64(y),
		"duration_ms": durationMs,
	})
}

// DoubleTap implements tools.UIRunner
func (r *RunnerAdapter) DoubleTap(ctx context.Context, x, y int) error {
	return r.runAction(ctx, "doubletap", map[string]interface{}{
		"x": float64(x),
		"y": float64(y),
	})
}

// ClearLastOutput clears cached output from previous action.
func (r *RunnerAdapter) ClearLastOutput() {
	r.lastOutput = nil
}

// LastOutput returns the cached output from the most recent RunStep execution.
func (r *RunnerAdapter) LastOutput() map[string]interface{} {
	return r.lastOutput
}
