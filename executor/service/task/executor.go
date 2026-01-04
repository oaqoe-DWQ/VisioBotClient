package task

import (
	"context"
	"encoding/base64"
	"fmt"
	"sync"
	"time"

	"github.com/lingcetech/lingce/httprunner/uixt"
	"github.com/lingcetech/lingce/httprunner/uixt/option"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/lingcetech/visiobotclient/executor/service/device"
	"github.com/lingcetech/visiobotclient/executor/uiagent/adb"
	"github.com/lingcetech/visiobotclient/executor/websocket"
	"github.com/rs/zerolog/log"
)

// TaskExecutor handles task execution with device drivers
type TaskExecutor struct {
	mu       sync.RWMutex
	running  map[string]context.CancelFunc
	eventHub *websocket.EventHub
}

var Executor = &TaskExecutor{
	running: make(map[string]context.CancelFunc),
}

// SetEventHub sets the event hub for broadcasting events
func (e *TaskExecutor) SetEventHub(hub *websocket.EventHub) {
	e.eventHub = hub
}

// Run starts executing a task
func (e *TaskExecutor) Run(task *model.Task) error {
	e.mu.Lock()
	if _, ok := e.running[task.ID]; ok {
		e.mu.Unlock()
		return fmt.Errorf("task %s is already running", task.ID)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(task.Timeout)*time.Second)
	e.running[task.ID] = cancel
	e.mu.Unlock()

	// Start execution in background
	go e.execute(ctx, task)
	return nil
}

// Stop stops a running task
func (e *TaskExecutor) Stop(taskID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	cancel, ok := e.running[taskID]
	if !ok {
		return fmt.Errorf("task %s is not running", taskID)
	}

	cancel()
	delete(e.running, taskID)
	return nil
}

// execute runs the actual task execution loop
func (e *TaskExecutor) execute(ctx context.Context, task *model.Task) {
	defer func() {
		e.mu.Lock()
		delete(e.running, task.ID)
		e.mu.Unlock()
	}()

	// Get device driver
	driver, err := device.Manager.GetDriver(task.DeviceID)
	if err != nil {
		e.failTask(task, fmt.Errorf("device not connected: %w", err))
		return
	}

	e.emitEvent(task.ID, model.EventTypeTaskStart, map[string]interface{}{
		"task_id": task.ID,
		"prompt":  task.Prompt,
	})

	// Main execution loop
	for stepIndex := 0; stepIndex < task.MaxSteps; stepIndex++ {
		select {
		case <-ctx.Done():
			e.completeTask(task, model.TaskStatusStopped, "task stopped or timeout")
			return
		default:
		}

		// Execute single step
		step, done, err := e.executeStep(ctx, task, driver, stepIndex)
		if err != nil {
			task.Steps = append(task.Steps, *step)
			e.failTask(task, err)
			return
		}

		task.Steps = append(task.Steps, *step)

		if done {
			e.completeTask(task, model.TaskStatusSucceeded, "task completed")
			return
		}

		// Small delay between steps
		time.Sleep(500 * time.Millisecond)
	}

	e.completeTask(task, model.TaskStatusFailed, "max steps reached")
}

// executeStep executes a single step
func (e *TaskExecutor) executeStep(ctx context.Context, task *model.Task, driver uixt.IDriver, index int) (*model.Step, bool, error) {
	step := &model.Step{
		Index:     index,
		StartTime: time.Now(),
		Success:   false,
	}

	e.emitEvent(task.ID, model.EventTypeStepStart, map[string]interface{}{
		"step_index": index,
	})

	// Take screenshot
	screenshot, err := e.takeScreenshot(driver)
	if err != nil {
		log.Warn().Err(err).Msg("failed to take screenshot")
	} else {
		step.Screenshot = screenshot
		e.emitEvent(task.ID, model.EventTypeScreenshot, map[string]interface{}{
			"step_index": index,
			"screenshot": screenshot,
		})
	}

	// TODO: Call AI service to determine next action
	// For now, use a placeholder action
	action, params, thought, done := e.planNextAction(task, step, index)

	step.Action = action
	if params != nil {
		step.Params = *params
	}
	step.Thought = thought

	e.emitEvent(task.ID, model.EventTypeAction, map[string]interface{}{
		"step_index": index,
		"action":     action,
		"params":     params,
		"thought":    thought,
	})

	// Execute the action
	if !done {
		err = e.executeAction(task.ID, driver, action, params)
		if err != nil {
			step.Error = err.Error()
			endTime := time.Now()
			step.EndTime = &endTime
			step.DurationMs = endTime.Sub(step.StartTime).Milliseconds()
			e.emitEvent(task.ID, model.EventTypeError, map[string]interface{}{
				"step_index": index,
				"error":      err.Error(),
			})
			return step, false, err
		}
	}

	endTime := time.Now()
	step.EndTime = &endTime
	step.DurationMs = endTime.Sub(step.StartTime).Milliseconds()
	step.Success = true

	e.emitEvent(task.ID, model.EventTypeStepEnd, map[string]interface{}{
		"step_index":  index,
		"success":     true,
		"duration_ms": step.DurationMs,
	})

	return step, done, nil
}

// planNextAction determines the next action (placeholder - will be replaced by AI)
func (e *TaskExecutor) planNextAction(task *model.Task, step *model.Step, index int) (string, *model.StepParams, string, bool) {
	// TODO: Integrate with AI service
	// For now, return a "wait" action after first step to simulate
	if index == 0 {
		return "screenshot", nil, "Taking initial screenshot to analyze the screen", false
	}

	// After first step, mark as done (placeholder behavior)
	return "done", nil, "Task analysis complete (AI integration pending)", true
}

// toRatioOrAbs converts coordinates to a format uixt understands.
// - If v is in [0,1], treat as ratio.
// - If v is in (1,1000], treat as 0-1000 relative coordinate and convert to ratio.
// - Otherwise treat as absolute coordinate.
func toRatioOrAbs(v float64) float64 {
	if v >= 0 && v <= 1 {
		return v
	}
	if v > 1 && v <= 1000 {
		return v / 1000.0
	}
	return v
}

// toAbsPoint converts (x,y) to absolute pixel coordinates.
// Supports ratio [0,1], relative (0,1000], and absolute (>1000 or >1 depending on screen).
func toAbsPoint(driver uixt.IDriver, x, y float64) (float64, float64, error) {
	// Already absolute pixels (heuristic)
	if (x > 1 && x > 1000) || (y > 1 && y > 1000) {
		return x, y, nil
	}

	size, err := driver.WindowSize()
	if err != nil {
		return x, y, err
	}

	// Ratio
	if x >= 0 && x <= 1 && y >= 0 && y <= 1 {
		return float64(size.Width) * x, float64(size.Height) * y, nil
	}

	// 0-1000 relative
	if x >= 0 && x <= 1000 && y >= 0 && y <= 1000 {
		return float64(size.Width) * (x / 1000.0), float64(size.Height) * (y / 1000.0), nil
	}

	// Fallback: assume already absolute
	return x, y, nil
}

// executeAction executes a specific action on the device
func (e *TaskExecutor) executeAction(taskID string, driver uixt.IDriver, action string, params *model.StepParams) error {
	// Determine driver type option if specified
	var opts []option.ActionOption
	if params != nil && params.DriverType != "" {
		switch params.DriverType {
		case "adb":
			opts = append(opts, option.WithADBDriver())
		case "uia2":
			opts = append(opts, option.WithUIA2Driver())
		}
	}

	switch action {
	case "tap":
		if params == nil {
			return fmt.Errorf("tap requires x and y coordinates")
		}
		if params.DriverType == "adb" {
			// Use direct ADB call to capture command
			xAbs, yAbs, err := toAbsPoint(driver, params.X, params.Y)
			if err != nil {
				return err
			}
			cmd, output, err := adb.Tap(float64(xAbs), float64(yAbs), taskID)
			if err != nil {
				return err
			}
			// Store ADB command info in current step (will be set by caller)
			e.setStepADBInfo(taskID, cmd, output)
			return nil
		}
		x := toRatioOrAbs(params.X)
		y := toRatioOrAbs(params.Y)
		return driver.TapXY(x, y, opts...)

	case "double_tap":
		if params == nil {
			return fmt.Errorf("double_tap requires x and y coordinates")
		}
		if params.DriverType == "adb" {
			// Use direct ADB call to capture command
			xAbs, yAbs, err := toAbsPoint(driver, params.X, params.Y)
			if err != nil {
				return err
			}
			cmd, output, err := adb.DoubleTap(float64(xAbs), float64(yAbs), taskID)
			if err != nil {
				return err
			}
			e.setStepADBInfo(taskID, cmd, output)
			return nil
		}
		x := toRatioOrAbs(params.X)
		y := toRatioOrAbs(params.Y)
		return driver.DoubleTap(x, y, opts...)

	case "long_press":
		if params == nil {
			return fmt.Errorf("long_press requires x and y coordinates")
		}
		if params.DriverType == "adb" {
			// Use direct ADB call to capture command
			xAbs, yAbs, err := toAbsPoint(driver, params.X, params.Y)
			if err != nil {
				return err
			}
			durationMs := 1000 // default 1 second
			if params.Duration > 0 {
				durationMs = int(params.Duration)
			}
			cmd, output, err := adb.LongPress(float64(xAbs), float64(yAbs), durationMs, taskID)
			if err != nil {
				return err
			}
			e.setStepADBInfo(taskID, cmd, output)
			return nil
		}
		xAbs, yAbs, err := toAbsPoint(driver, params.X, params.Y)
		if err != nil {
			return err
		}
		// params.Duration is treated as milliseconds in executor; uixt option.WithDuration expects seconds.
		if params.Duration > 0 {
			opts = append(opts, option.WithDuration(params.Duration/1000.0))
		}
		return driver.TouchAndHold(xAbs, yAbs, opts...)

	case "swipe":
		if params == nil {
			return fmt.Errorf("swipe requires from_x, from_y, to_x, to_y")
		}
		if params.DriverType == "adb" {
			// Use direct ADB call to capture command
			fromXAbs, fromYAbs, err := toAbsPoint(driver, params.FromX, params.FromY)
			if err != nil {
				return err
			}
			toXAbs, toYAbs, err := toAbsPoint(driver, params.ToX, params.ToY)
			if err != nil {
				return err
			}
			cmd, output, err := adb.Swipe(float64(fromXAbs), float64(fromYAbs), float64(toXAbs), float64(toYAbs), taskID)
			if err != nil {
				return err
			}
			e.setStepADBInfo(taskID, cmd, output)
			return nil
		}
		fromX := toRatioOrAbs(params.FromX)
		fromY := toRatioOrAbs(params.FromY)
		toX := toRatioOrAbs(params.ToX)
		toY := toRatioOrAbs(params.ToY)
		return driver.Swipe(fromX, fromY, toX, toY, opts...)

	case "input":
		if params == nil || params.Text == "" {
			return fmt.Errorf("input requires text")
		}
		// Prefer ADB Keyboard when driverType is explicitly adb
		if params.DriverType == "adb" {
			err := adb.TypeText(params.Text, taskID)
			if err != nil {
				return err
			}
			// Note: TypeText doesn't return command string, but we can construct it
			cmd := fmt.Sprintf("adb shell input text (via ADB Keyboard)")
			e.setStepADBInfo(taskID, cmd, "")
			return nil
		}
		return driver.Input(params.Text, opts...)

	case "launch":
		if params == nil || params.PackageName == "" {
			return fmt.Errorf("launch requires package_name")
		}
		if params.DriverType == "adb" {
			cmd, output, err := adb.LaunchApp(params.PackageName, taskID)
			if err != nil {
				return err
			}
			e.setStepADBInfo(taskID, cmd, output)
			return nil
		}
		return driver.AppLaunch(params.PackageName)

	case "takeover":
		// Notify UI to take over (login/captcha/etc.)
		message := "User intervention required"
		if params != nil && params.Text != "" {
			message = params.Text
		}
		e.emitEvent(taskID, model.EventTypeTakeover, map[string]interface{}{
			"message": message,
		})
		return nil

	case "back":
		if params.DriverType == "adb" {
			cmd, output, err := adb.Back(taskID)
			if err != nil {
				return err
			}
			e.setStepADBInfo(taskID, cmd, output)
			return nil
		}
		return driver.Back()

	case "home":
		if params.DriverType == "adb" {
			cmd, output, err := adb.Home(taskID)
			if err != nil {
				return err
			}
			e.setStepADBInfo(taskID, cmd, output)
			return nil
		}
		return driver.Home()

	case "screenshot":
		// Screenshot-only action, no device interaction needed
		return nil

	case "wait":
		duration := 1 * time.Second
		if params != nil && params.Duration > 0 {
			duration = time.Duration(params.Duration) * time.Millisecond
		}
		time.Sleep(duration)
		return nil

	case "done":
		return nil

	default:
		return fmt.Errorf("unknown action: %s", action)
	}
}

// takeScreenshot captures a screenshot from the device
func (e *TaskExecutor) takeScreenshot(driver uixt.IDriver) (string, error) {
	raw, err := driver.ScreenShot()
	if err != nil {
		return "", err
	}
	// Return base64 encoded screenshot
	return base64.StdEncoding.EncodeToString(raw.Bytes()), nil
}

// emitEvent broadcasts an event to connected clients
func (e *TaskExecutor) emitEvent(taskID string, eventType model.EventType, payload map[string]interface{}) {
	event := &model.TaskEvent{
		Type:      eventType,
		Timestamp: time.Now(),
		TaskID:    taskID,
		Payload:   payload,
	}

	// Prefer websocket package broadcaster (keeps behavior consistent with HandleTaskEvents)
	websocket.BroadcastEvent(taskID, event)
	if e.eventHub != nil {
		e.eventHub.Broadcast(taskID, event)
	}

	log.Debug().
		Str("task_id", taskID).
		Str("event_type", string(eventType)).
		Interface("payload", payload).
		Msg("task event")
}

// failTask marks task as failed
func (e *TaskExecutor) failTask(task *model.Task, err error) {
	now := time.Now()
	task.Status = model.TaskStatusFailed
	task.CompletedAt = &now
	task.Error = err.Error()

	e.emitEvent(task.ID, model.EventTypeTaskEnd, map[string]interface{}{
		"status": "failed",
		"error":  err.Error(),
	})
}

// setStepADBInfo sets ADB command information for the current step of a task
func (e *TaskExecutor) setStepADBInfo(taskID, cmd, output string) {
	taskStore.mu.Lock()
	defer taskStore.mu.Unlock()

	task, ok := taskStore.tasks[taskID]
	if !ok {
		return
	}

	// Find the last step (current step being executed)
	if len(task.Steps) > 0 {
		lastStep := &task.Steps[len(task.Steps)-1]
		lastStep.AdbCommand = cmd
		lastStep.AdbOutput = output
	}
}

// completeTask marks task as completed
func (e *TaskExecutor) completeTask(task *model.Task, status model.TaskStatus, message string) {
	now := time.Now()
	task.Status = status
	task.CompletedAt = &now

	e.emitEvent(task.ID, model.EventTypeTaskEnd, map[string]interface{}{
		"status":  status,
		"message": message,
	})
}
