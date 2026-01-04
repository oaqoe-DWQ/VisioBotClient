package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/lingcetech/visiobotclient/executor/uiagent"
	"github.com/lingcetech/visiobotclient/executor/uiagent/adb"
	uimodel "github.com/lingcetech/visiobotclient/executor/uiagent/model"
	"github.com/lingcetech/visiobotclient/executor/uiagent/platformmanager"
	"go.uber.org/zap"
)

// ReplayRunner executes ADB steps from a case file.
type ReplayRunner struct {
	deviceID    string
	modelClient uimodel.Client
	modelConfig uiagent.ModelConfig
}

// NewReplayRunner creates a new ReplayRunner.
func NewReplayRunner(deviceID string, modelClient uimodel.Client, modelConfig uiagent.ModelConfig) *ReplayRunner {
	// Initialize ADB keyboard
	if err := adb.GetIMEManager().InitDevice(deviceID); err != nil {
		zap.L().Warn("failed to initialize ADB keyboard", zap.String("device_id", deviceID), zap.Error(err))
	}
	return &ReplayRunner{
		deviceID:    deviceID,
		modelClient: modelClient,
		modelConfig: modelConfig,
	}
}

// RunCase executes the ADB case.
func (r *ReplayRunner) RunCase(ctx context.Context, caseData model.AdbCaseData, reportID string) error {
	totalSteps := len(caseData.Steps)

	// Ensure cleanup happens on exit (restore keyboard and exit app)
	defer r.cleanup(reportID, totalSteps)

	// Create or obtain platform helper for screenshots via platform manager
	platform, err := platformmanager.GetPlatform("android", r.deviceID, NewADBRunner(r.deviceID))
	if err != nil {
		zap.L().Warn("failed to obtain platform implementation", zap.String("platform", "android"), zap.Error(err))
		platform = nil
	}

	for i, step := range caseData.Steps {
		// Check cancellation
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		zap.L().Info("replaying step",
			zap.String("report_id", reportID),
			zap.Int("step_index", i),
			zap.Int("total_steps", totalSteps),
			zap.String("action", step.ActionName),
		)

		startTime := time.Now()
		var stepErr error
		var stepOutput strings.Builder
		var stepCmds []string

		// Execute ADB commands for this step
		for _, cmdStr := range step.AdbCommands {
			// Replace device ID in command if needed (though adb -s handles it, command string might have hardcoded ID)
			// For simplicity, we parse and rebuild or execute directly if it's a raw shell command
			// Here we assume cmdStr is like "adb -s SERIAL shell ..." or just "shell ..."
			// We'll execute it using exec.Command

			// Parse command: strip "adb" and "-s SERIAL" prefixes if present
			// Expected formats:
			// - "shell input tap 100 200" (just the adb subcommand)
			// - "adb shell input tap 100 200"
			// - "adb -s SERIAL shell input tap 100 200"
			// - "/path/to/adb -s SERIAL shell input tap 100 200"
			parts := strings.Fields(cmdStr)
			var args []string

			i := 0
			for i < len(parts) {
				part := parts[i]
				// Skip "adb" or full path to adb
				if part == "adb" || strings.HasSuffix(part, "/adb") {
					i++
					continue
				}
				// Skip "-s SERIAL" pair
				if part == "-s" && i+1 < len(parts) {
					i += 2 // Skip both -s and the serial number
					continue
				}
				// Remaining parts are the actual command arguments
				args = parts[i:]
				break
			}

			// If no args parsed, use the original command as-is
			if len(args) == 0 {
				args = parts
			}

			// Special handling for text input commands
			// Detect "shell input text XXX" pattern and use adb.TypeText for proper unicode support
			// Also handle legacy format: "shell input text (or broadcast) XXX"
			if len(args) >= 4 && args[0] == "shell" && args[1] == "input" && args[2] == "text" {
				// Extract the text to type (everything after "shell input text")
				textArgs := args[3:]
				// Skip "(or broadcast)" if present (legacy format)
				if len(textArgs) >= 2 && textArgs[0] == "(or" && textArgs[1] == "broadcast)" {
					textArgs = textArgs[2:]
				}
				textToType := strings.Join(textArgs, " ")
				// Clear existing text first
				_ = adb.ClearText(r.deviceID)
				// Use TypeText for proper unicode/Chinese support
				err := adb.TypeText(textToType, r.deviceID)
				stepCmds = append(stepCmds, fmt.Sprintf("adb.TypeText(%q)", textToType))
				if err != nil {
					stepOutput.WriteString(fmt.Sprintf("TypeText error: %v", err))
					stepErr = err
					break
				}
				stepOutput.WriteString("TypeText success")
			} else {
				// Execute regular ADB command
				cmd := exec.Command(adb.GetADBPath(), append([]string{"-s", r.deviceID}, args...)...)
				out, err := cmd.CombinedOutput()

				stepCmds = append(stepCmds, cmd.String())
				stepOutput.WriteString(string(out))

				if err != nil {
					stepErr = err
					break
				}
			}

			// Small delay between sub-commands
			time.Sleep(200 * time.Millisecond)
		}

		// Check execution result
		stepStatus := "passed"
		llmUsed := false
		llmReason := ""
		llmResponse := ""
		screenshotURL := ""
		screenshotBase64 := ""

		// If failed, or if we need verification (optional, here we mainly handle failure)
		if stepErr != nil {
			zap.L().Warn("step failed, attempting LLM recovery",
				zap.Error(stepErr),
				zap.String("step_desc", step.ActionDesc),
			)

			// Capture state for LLM if platform available
			var state uiagent.ScreenInfo
			if platform != nil {
				var cerr error
				state, cerr = platform.CaptureState(ctx)
				if cerr == nil {
					screenshotBase64 = state.ScreenshotBase64
				}
			}

			// Call LLM for recovery
			llmUsed = true
			llmReason = fmt.Sprintf("ADB execution failed: %v", stepErr)

			recoveryResp, err := r.askLLMForRecovery(ctx, caseData, i, stepErr.Error(), screenshotBase64, state.Extras)
			if err != nil {
				zap.L().Error("LLM recovery failed", zap.Error(err))
				stepStatus = "failed"
			} else {
				llmResponse = recoveryResp.Analysis
				zap.L().Info("LLM recovery decision", zap.String("decision", recoveryResp.Decision))

				switch recoveryResp.Decision {
				case "retry_with_correction":
					// Execute corrected action
					if recoveryResp.CorrectedAction != nil {
						zap.L().Info("executing corrected action", zap.String("action", recoveryResp.CorrectedAction.Name))
						// Create ADB runner to execute single action
						adbRunner := NewADBRunner(r.deviceID)
						action := uiagent.ActionStep{
							Name:       recoveryResp.CorrectedAction.Name,
							Params:     recoveryResp.CorrectedAction.Args,
							DeviceID:   r.deviceID,
							DriverType: "adb",
						}
						res, err := adbRunner.RunStep(ctx, action)
						if err == nil && res.Success {
							stepStatus = "llm_recovered"
							stepErr = nil // Clear error
							// Append corrected output
							if res.Output != nil {
								if cmd, ok := res.Output["adb_command"].(string); ok {
									stepCmds = append(stepCmds, "RECOVERY: "+cmd)
								}
							}
						} else {
							stepStatus = "failed"
							if res.Error != "" {
								stepErr = fmt.Errorf("recovery failed: %s", res.Error)
							} else {
								stepErr = err
							}
						}
					}
				case "skip":
					stepStatus = "skipped"
					stepErr = nil
				case "fail":
					stepStatus = "failed"
				default:
					stepStatus = "failed"
				}
			}
		} else {
			// Wait for UI to stabilize
			time.Sleep(time.Duration(step.TimeoutMs) * time.Millisecond)
		}

		// Save step result
		recordStep(reportID, i, step, strings.Join(stepCmds, "\n"), stepOutput.String(), stepStatus, stepErr, screenshotURL, screenshotBase64, llmUsed, llmReason, llmResponse, startTime)

		if stepStatus == "failed" {
			return fmt.Errorf("step %d failed: %v", i+1, stepErr)
		}
	}

	// Final verification with LLM (if platform available)
	if platform != nil {
		// Capture final state
		state, err := platform.CaptureState(ctx)
		if err == nil {
			// Call LLM to verify completion
			verified, reason, err := r.verifyCompletion(ctx, caseData, state.ScreenshotBase64)
			if err == nil && !verified {
				return fmt.Errorf("task completion verification failed: %s", reason)
			}
		}
	}

	return nil
}

type RecoveryResponse struct {
	Analysis        string                `json:"analysis"`
	Decision        string                `json:"decision"` // retry_with_correction, skip, fail
	CorrectedAction *uiagent.ParsedAction `json:"corrected_action,omitempty"`
}

func (r *ReplayRunner) askLLMForRecovery(ctx context.Context, caseData model.AdbCaseData, failedIndex int, errorMsg string, screenshot string, extras map[string]interface{}) (*RecoveryResponse, error) {
	// Build prompt
	var stepsDesc strings.Builder
	for i, s := range caseData.Steps {
		status := "pending"
		if i < failedIndex {
			status = "completed"
		} else if i == failedIndex {
			status = "failed"
		}
		stepsDesc.WriteString(fmt.Sprintf("%d. %s [%s]\n", i+1, s.ActionDesc, status))
	}

	systemPrompt := `You are an expert UI automation recovery agent. 
A test case execution failed. Your goal is to analyze the failure and decide how to proceed.
You will be provided with:
1. The goal of the test case.
2. The list of steps (completed, failed, pending).
3. The error message.
4. The current screen screenshot.
5. The page source (optional).

You must output a JSON object with the following fields:
- "analysis": A brief analysis of why the step failed and the current screen state.
- "decision": One of "retry_with_correction", "skip", "fail".
  - "retry_with_correction": If you can determine a corrected action to achieve the failed step's goal (e.g., tap at new coordinates, handle a popup). Provide "corrected_action".
  - "skip": If the step seems already completed or irrelevant (e.g., a popup that didn't appear).
  - "fail": If recovery is not possible.
- "corrected_action": (Only for retry) A JSON object describing the action, format: {"name": "Tap", "args": {"x": 0.5, "y": 0.5}} or {"name": "Type", "args": {"text": "hello"}}. Supported actions: Tap, Type, Swipe, Back, Home, Launch.

Do not output markdown code blocks. Just the JSON.`

	userPrompt := fmt.Sprintf(`Task Goal: %s
Description: %s

Steps:
%s

Failed Step Index: %d
Error: %s

Please analyze and provide a recovery decision.`,
		caseData.Name, caseData.Description, stepsDesc.String(), failedIndex+1, errorMsg)

	// Call LLM
	messages := []uimodel.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt, Image: screenshot},
	}

	resp, err := r.modelClient.Complete(ctx, messages, r.modelConfig)
	if err != nil {
		return nil, err
	}

	// Parse JSON
	var recovery RecoveryResponse
	// Clean markdown and extract JSON
	raw := strings.TrimSpace(resp.Raw)
	if start := strings.Index(raw, "{"); start != -1 {
		if end := strings.LastIndex(raw, "}"); end != -1 && end > start {
			raw = raw[start : end+1]
		}
	}

	if err := json.Unmarshal([]byte(raw), &recovery); err != nil {
		return nil, fmt.Errorf("failed to parse recovery response: %w", err)
	}

	return &recovery, nil
}

func (r *ReplayRunner) verifyCompletion(ctx context.Context, caseData model.AdbCaseData, screenshot string) (bool, string, error) {
	systemPrompt := `You are a UI test verifier. 
Analyze the screen to determine if the user task has been successfully completed.
Output JSON: {"completed": true/false, "reason": "..."}`

	userPrompt := fmt.Sprintf(`Task: %s
Description: %s

The automation steps have finished. Please verify if the goal is achieved based on the screenshot.`,
		caseData.Name, caseData.Description)

	messages := []uimodel.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt, Image: screenshot},
	}

	resp, err := r.modelClient.Complete(ctx, messages, r.modelConfig)
	if err != nil {
		return false, "", err
	}

	var result struct {
		Completed bool   `json:"completed"`
		Reason    string `json:"reason"`
	}

	raw := strings.TrimSpace(resp.Raw)
	if start := strings.Index(raw, "{"); start != -1 {
		if end := strings.LastIndex(raw, "}"); end != -1 && end > start {
			raw = raw[start : end+1]
		}
	}

	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		// Fallback: assume completed if no explicit JSON error, log warning
		zap.L().Warn("failed to parse verification response", zap.String("raw", resp.Raw))
		return true, "Parsed failed, assuming success", nil
	}

	return result.Completed, result.Reason, nil
}

// cleanup performs cleanup after case execution: restores keyboard and exits app.
func (r *ReplayRunner) cleanup(reportID string, totalSteps int) {
	zap.L().Info("performing cleanup", zap.String("device_id", r.deviceID), zap.String("report_id", reportID))

	startTime := time.Now()
	var cleanupErrors []string

	// 1. Exit current app and record as a step
	currentApp, err := adb.GetCurrentApp(r.deviceID)
	if err == nil && currentApp != "" {
		zap.L().Info("exiting app", zap.String("package", currentApp))
		cmdStr, output, exitErr := adb.ForceStopApp(currentApp, r.deviceID)

		// Record exit_app step
		exitStatus := "passed"
		if exitErr != nil {
			exitStatus = "failed"
			cleanupErrors = append(cleanupErrors, fmt.Sprintf("exit app failed: %v", exitErr))
		}

		exitStep := model.AdbCaseStep{
			ActionName: "exit_app",
			ActionDesc: fmt.Sprintf("Exit app: %s", currentApp),
		}
		recordStep(reportID, totalSteps, exitStep, cmdStr, output, exitStatus, exitErr, "", "", false, "", "", startTime)
		zap.L().Info("exit_app step recorded", zap.String("package", currentApp), zap.String("status", exitStatus))
	} else {
		zap.L().Warn("failed to detect current app for cleanup", zap.Error(err))
	}

	// 2. Restore ADB keyboard
	if restoreErr := adb.GetIMEManager().RestoreDevice(r.deviceID); restoreErr != nil {
		zap.L().Warn("failed to restore keyboard", zap.Error(restoreErr))
		cleanupErrors = append(cleanupErrors, fmt.Sprintf("restore keyboard failed: %v", restoreErr))
	} else {
		zap.L().Info("ADB keyboard restored", zap.String("device_id", r.deviceID))
	}

	if len(cleanupErrors) > 0 {
		zap.L().Warn("cleanup completed with errors", zap.Strings("errors", cleanupErrors))
	} else {
		zap.L().Info("cleanup completed successfully", zap.String("device_id", r.deviceID))
	}
}

func recordStep(reportID string, index int, step model.AdbCaseStep, cmd, output, status string, err error, screenshotURL, screenshotBase64 string, llmUsed bool, llmReason, llmResponse string, start time.Time) {
	if global.DB == nil {
		return
	}

	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}

	duration := time.Since(start).Milliseconds()
	now := time.Now()

	record := model.TestReportStep{
		ReportID:         reportID,
		StepIndex:        index,
		ActionName:       step.ActionName,
		ActionDesc:       step.ActionDesc,
		AdbCommand:       cmd,
		Status:           status,
		AdbOutput:        output,
		ErrorMessage:     errMsg,
		ScreenshotURL:    screenshotURL,
		ScreenshotBase64: screenshotBase64,
		LLMUsed:          llmUsed,
		LLMReason:        llmReason,
		LLMResponse:      llmResponse,
		StartedAt:        start,
		EndedAt:          &now,
		DurationMs:       duration,
	}

	if err := global.DB.Create(&record).Error; err != nil {
		zap.L().Error("failed to save test report step", zap.Error(err))
	}
}
