package uicase

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lingcetech/visiobotclient/executor/ai"
	"github.com/lingcetech/visiobotclient/executor/config"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/lingcetech/visiobotclient/executor/service/device"
	"github.com/lingcetech/visiobotclient/executor/uiagent"
	"github.com/lingcetech/visiobotclient/executor/uiagent/runner"
	"go.uber.org/zap"
)

type CaseService struct{}

var (
	runningCaseExecutions sync.Map // map[string]context.CancelFunc
)

// ListCases returns all saved UI cases.
func (s *CaseService) ListCases(c *gin.Context) {
	if global.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database not initialized"})
		return
	}
	var cases []*model.UICase
	if err := global.DB.Order("updated_at desc").Find(&cases).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, model.UICaseListResponse{
		Cases: cases,
		Total: len(cases),
	})
}

// GetCase returns one case by id.
func (s *CaseService) GetCase(c *gin.Context) {
	if global.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database not initialized"})
		return
	}
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}
	var uc model.UICase
	if err := global.DB.First(&uc, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "case not found"})
		return
	}
	c.JSON(http.StatusOK, model.UICaseResponse{Case: &uc})
}

// DeleteCase removes a case record (file is not deleted here to keep safe).
func (s *CaseService) DeleteCase(c *gin.Context) {
	if global.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database not initialized"})
		return
	}
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}
	if err := global.DB.Delete(&model.UICase{}, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "case deleted"})
}

// ReplayCase loads a saved case and runs it via HRPRunner.
// Note: This method is deprecated as case data is now stored in database instead of files.
func (s *CaseService) ReplayCase(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "replay from file is not supported, use ExecuteCaseFromDB instead"})
}

// ExecuteCaseFromDB loads case steps from database and executes them asynchronously, creating a test report.
func (s *CaseService) ExecuteCaseFromDB(c *gin.Context) {
	if global.DB == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database not initialized"})
		return
	}
	caseIDStr := c.Param("id")
	caseID, err := strconv.ParseUint(caseIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid case id"})
		return
	}

	var req struct {
		DeviceID string `json:"device_id" binding:"required"`
		ModelID  uint   `json:"model_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get case info
	var uiCase model.UICase
	if err := global.DB.First(&uiCase, caseID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "case not found"})
		return
	}

	// Get case steps from database
	var steps []model.UICaseStep
	if err := global.DB.Where("case_id = ?", caseID).Order("step_index ASC").Find(&steps).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load case steps"})
		return
	}

	if len(steps) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "case has no steps"})
		return
	}

	// Get model info
	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, req.ModelID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	// Create test report
	reportID := uuid.New().String()
	report := model.TestReport{
		ReportID:         reportID,
		CaseID:           uint(caseID),
		CaseName:         uiCase.Name,
		DeviceID:         req.DeviceID,
		ModelName:        llmModel.Name,
		OriginalDeviceID: uiCase.DeviceID,
		Status:           "running",
		TotalSteps:       len(steps),
		ReportType:       "case",
		StartedAt:        time.Now(),
	}
	if err := global.DB.Create(&report).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create report record"})
		return
	}

	// Start async execution
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		runningCaseExecutions.Store(reportID, cancel)

		defer func() {
			cancel()
			runningCaseExecutions.Delete(reportID)
		}()

		start := time.Now()
		runErr := s.executeCaseSteps(ctx, steps, uiCase, req.DeviceID, reportID)
		duration := time.Since(start).Milliseconds()
		now := time.Now()

		// Cleanup: stop apps if needed
		if drv, drvErr := device.Manager.GetDriver(req.DeviceID); drvErr == nil {
			if devObj := drv.GetDevice(); devObj != nil {
				if androidDev, ok := devObj.(interface {
					RunShellCommand(cmd string, args ...string) (string, error)
				}); ok {
					// Stop current focused app
					if out, err := androidDev.RunShellCommand("sh", "-c", "dumpsys window | grep mCurrentFocus"); err == nil {
						// Parse package from: mCurrentFocus=Window{5879f29 u0 com.tencent.mobileqq/com.tencent.mobileqq.activity.ChatActivity}
						re := regexp.MustCompile(`mCurrentFocus=Window\{.*\s+([^\s/]+)/`)
						if matches := re.FindStringSubmatch(out); len(matches) >= 2 {
							currentPkg := matches[1]
							if currentPkg != "" && currentPkg != "com.android.systemui" {
								_, _ = androidDev.RunShellCommand("am", "force-stop", currentPkg)
							}
						}
					}
				}
			}
		}

		// Update report status
		status := "passed"
		errMsg := ""
		if runErr != nil {
			status = "failed"
			errMsg = runErr.Error()
		}

		// Count stats from steps
		var passed, recovered, failed, skipped, llmCalls int64
		global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", reportID, "passed").Count(&passed)
		global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", reportID, "llm_recovered").Count(&recovered)
		passed += recovered
		global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", reportID, "failed").Count(&failed)
		global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", reportID, "skipped").Count(&skipped)
		global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND llm_used = ?", reportID, true).Count(&llmCalls)

		updateData := map[string]interface{}{
			"status":         status,
			"completed_at":   now,
			"duration_ms":    duration,
			"error_message":  errMsg,
			"passed_steps":   int(passed),
			"failed_steps":   int(failed),
			"skipped_steps":  int(skipped),
			"llm_call_count": int(llmCalls),
		}
		global.DB.Model(&model.TestReport{}).Where("report_id = ?", reportID).Updates(updateData)

		zap.L().Info("case execution finished",
			zap.String("report_id", reportID),
			zap.String("status", status),
		)
	}()

	c.JSON(http.StatusOK, gin.H{
		"message":   "execution started",
		"report_id": reportID,
	})
}

// parseADBCommandToParams parses ADB command string or action description and extracts parameters for ActionStep
func (s *CaseService) parseADBCommandToParams(command string, actionDesc string, params *map[string]interface{}) error {
	// First try to parse as ADB command
	if command != "" {
		return s.parseADBCommandString(command, params)
	}

	// If no ADB command, try to parse from action description
	if actionDesc != "" {
		return s.parseActionDescription(actionDesc, params)
	}

	return fmt.Errorf("empty command and description")
}

// parseADBCommandString parses traditional ADB command string
func (s *CaseService) parseADBCommandString(command string, params *map[string]interface{}) error {
	commands := strings.Split(command, " && ")
	if len(commands) == 0 {
		return fmt.Errorf("empty command")
	}

	// Process the first command (primary action)
	parts := strings.Fields(commands[0])

	// Skip 'adb' and '-s deviceID' if present
	startIndex := 0
	if len(parts) > 0 && strings.ToLower(parts[0]) == "adb" {
		startIndex = 1
		// Skip device specifier if present
		if len(parts) > 2 && parts[1] == "-s" {
			startIndex = 3
		}
	}

	if len(parts) <= startIndex {
		return fmt.Errorf("invalid command format")
	}

	// Now parts[startIndex:] should start with "shell"
	if strings.ToLower(parts[startIndex]) != "shell" {
		return fmt.Errorf("invalid command format: expected 'shell', got '%s'", parts[startIndex])
	}

	if len(parts) <= startIndex+1 {
		return fmt.Errorf("invalid command format")
	}

	switch strings.ToLower(parts[startIndex+1]) {
	case "input":
		if len(parts) >= startIndex+3 {
			switch strings.ToLower(parts[startIndex+2]) {
			case "tap":
				if len(parts) >= startIndex+5 {
					if x, err := strconv.ParseFloat(parts[startIndex+3], 64); err == nil {
						if y, err := strconv.ParseFloat(parts[startIndex+4], 64); err == nil {
							(*params)["x"] = x
							(*params)["y"] = y
						}
					}
				}
			case "text":
				if len(parts) >= startIndex+4 {
					// Reconstruct text from remaining parts (may contain spaces)
					textParts := parts[startIndex+3:]
					(*params)["text"] = strings.Join(textParts, " ")
				}
			case "swipe":
				if len(parts) >= startIndex+7 {
					if fromX, err := strconv.ParseFloat(parts[startIndex+3], 64); err == nil {
						if fromY, err := strconv.ParseFloat(parts[startIndex+4], 64); err == nil {
							if toX, err := strconv.ParseFloat(parts[startIndex+5], 64); err == nil {
								if toY, err := strconv.ParseFloat(parts[startIndex+6], 64); err == nil {
									(*params)["from_x"] = fromX
									(*params)["from_y"] = fromY
									(*params)["to_x"] = toX
									(*params)["to_y"] = toY
								}
							}
						}
					}
				}
			case "keyevent":
				// Handle keyevent commands like "shell input keyevent 4"
				if len(parts) >= startIndex+4 {
					keyCode := parts[startIndex+3]
					switch keyCode {
					case "4":
						// This is a back button press, no special params needed
					case "KEYCODE_HOME", "3":
						// This is a home button press, no special params needed
					}
				}
			}
		}
	case "am":
		if len(parts) >= startIndex+4 && parts[startIndex+2] == "start" {
			// Parse launch command: shell am start -n package/activity
			for i := startIndex + 3; i < len(parts); i++ {
				if parts[i] == "-n" && i+1 < len(parts) {
					packageName := strings.Split(parts[i+1], "/")[0]
					(*params)["package"] = packageName
					break
				}
			}
		}
	case "monkey":
		// Handle monkey launch commands
		if len(parts) >= startIndex+3 && parts[startIndex+2] == "-p" && len(parts) >= startIndex+4 {
			// shell monkey -p package -c android.intent.category.LAUNCHER 1
			for i := startIndex + 3; i < len(parts); i++ {
				if parts[i] == "-p" && i+1 < len(parts) {
					(*params)["package"] = parts[i+1]
					break
				}
			}
		}
	}

	return nil
}

// parseActionDescription parses action description like "Step 6: do(action=\"Tap\", element=[880,85])"
func (s *CaseService) parseActionDescription(actionDesc string, params *map[string]interface{}) error {
	// Extract the do(...) part from action description
	// Format: "Step X: do(action=\"ActionName\", param1=value1, param2=value2, ...)"
	doStart := strings.Index(actionDesc, "do(")
	if doStart == -1 {
		return fmt.Errorf("invalid action description format: no do() found")
	}

	doEnd := strings.Index(actionDesc[doStart:], ")")
	if doEnd == -1 {
		return fmt.Errorf("invalid action description format: unclosed do()")
	}

	doContent := actionDesc[doStart+3 : doStart+doEnd]

	// Parse parameters from do() content using a more robust method
	// that handles commas within parameter values like element=[500,140]
	var parts []string
	current := ""
	inQuote := false
	inBracket := 0

	for _, r := range doContent {
		switch r {
		case '"':
			inQuote = !inQuote
			current += string(r)
		case '[':
			inBracket++
			current += string(r)
		case ']':
			inBracket--
			current += string(r)
		case ',':
			if !inQuote && inBracket == 0 {
				// This is a parameter separator
				parts = append(parts, current)
				current = ""
			} else {
				// This is a comma within a parameter value
				current += string(r)
			}
		default:
			current += string(r)
		}
	}

	// Add the last part
	if current != "" {
		parts = append(parts, current)
	}

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		// Split key="value" or key=[value1,value2]
		equalIndex := strings.Index(part, "=")
		if equalIndex == -1 {
			continue
		}

		key := strings.TrimSpace(part[:equalIndex])
		value := strings.TrimSpace(part[equalIndex+1:])

		// Remove quotes if present
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}

		// Handle different parameter types
		switch key {
		case "action":
			// Store action type in params for later use
			(*params)["action"] = value
		case "element":
			// Parse [x,y] format
			if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
				coords := strings.Trim(value, "[]")
				coordParts := strings.Split(coords, ",")
				if len(coordParts) >= 2 {
					if x, err := strconv.ParseFloat(strings.TrimSpace(coordParts[0]), 64); err == nil {
						if y, err := strconv.ParseFloat(strings.TrimSpace(coordParts[1]), 64); err == nil {
							(*params)["x"] = x
							(*params)["y"] = y
						}
					}
				}
			}
		case "text":
			(*params)["text"] = value
		case "package":
			(*params)["package"] = value
		case "from_element", "to_element":
			// Handle swipe coordinates [x,y]
			if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
				coords := strings.Trim(value, "[]")
				coordParts := strings.Split(coords, ",")
				if len(coordParts) >= 2 {
					if x, err := strconv.ParseFloat(strings.TrimSpace(coordParts[0]), 64); err == nil {
						if y, err := strconv.ParseFloat(strings.TrimSpace(coordParts[1]), 64); err == nil {
							if key == "from_element" {
								(*params)["from_x"] = x
								(*params)["from_y"] = y
							} else {
								(*params)["to_x"] = x
								(*params)["to_y"] = y
							}
						}
					}
				}
			}
		}
	}

	return nil
}

// executeCaseSteps executes the case steps from database and records them in test report
func (s *CaseService) executeCaseSteps(ctx context.Context, steps []model.UICaseStep, uiCase model.UICase, deviceID, reportID string) error {
	// Get config for ADB path
	cfg, _ := config.Load()
	adbPath := "adb" // Default to "adb"
	if cfg != nil && cfg.ADB.Path != "" {
		// Use configured ADB path if available
		adbPath = cfg.ADB.Path
	}
	zap.L().Info("Using ADB path", zap.String("adb_path", adbPath))

	for i, step := range steps {
		select {
		case <-ctx.Done():
			// Execution was cancelled
			return ctx.Err()
		default:
		}

		startTime := time.Now()

		// Convert result to step record
		stepRecord := model.TestReportStep{
			ReportID:   reportID,
			StepIndex:  i,
			ActionName: step.ActionName,
			ActionDesc: step.ActionDesc,
			AdbCommand: step.AdbCommand,
			StartedAt:  startTime,
			LLMUsed:    false,
		}

		// Initialize variables for command execution
		var output string
		var err error

		// Always use action_desc to parse parameters and execute ADB command
		zap.L().Info("Using action_desc to execute step",
			zap.String("report_id", reportID),
			zap.Int("step_index", i),
			zap.String("action_desc", step.ActionDesc),
		)

		// Create ADB runner for the device
		adbRunner := runner.NewADBRunner(deviceID)

		// Convert UICaseStep to ActionStep for ADBRunner
		actionStep := uiagent.ActionStep{
			Name:   step.ActionName,
			Params: make(map[string]interface{}),
		}

		// Parse parameters from action description
		parseErr := s.parseADBCommandToParams("", step.ActionDesc, &actionStep.Params)
		if parseErr != nil {
			// Record failed step
			endTime := time.Now()
			stepRecord.Status = "failed"
			stepRecord.ErrorMessage = fmt.Sprintf("failed to parse action description: %v", parseErr)
			stepRecord.EndedAt = &endTime
			stepRecord.DurationMs = endTime.Sub(startTime).Milliseconds()
			global.DB.Create(&stepRecord)
			continue
		}

		// Update action name from parsed params if available
		if parsedAction, exists := actionStep.Params["action"].(string); exists && parsedAction != "" {
			actionStep.Name = parsedAction
			// Remove action from params as it's not needed anymore
			delete(actionStep.Params, "action")
			zap.L().Info("Updated action name from action_desc",
				zap.String("old_action", step.ActionName),
				zap.String("new_action", parsedAction),
				zap.String("report_id", reportID),
				zap.Int("step_index", i),
			)
		}

		// Log the current state for debugging
		zap.L().Info("Before package name update",
			zap.String("step_action_name", step.ActionName),
			zap.String("action_step_name", actionStep.Name),
			zap.String("ui_case_package_name", uiCase.PackageName),
			zap.Any("current_params", actionStep.Params),
			zap.String("report_id", reportID),
			zap.Int("step_index", i),
		)

		// Log the full uiCase object for debugging
		zap.L().Info("Full UICase Object from Database",
			zap.Uint("case_id", uiCase.ID),
			zap.String("case_name", uiCase.Name),
			zap.String("package_name", uiCase.PackageName),
			zap.String("format", uiCase.Format),
			zap.String("device_id", uiCase.DeviceID),
			zap.String("tags", uiCase.Tags),
			zap.String("remarks", uiCase.Remarks),
			zap.Time("created_at", uiCase.CreatedAt),
			zap.Time("updated_at", uiCase.UpdatedAt),
			zap.String("report_id", reportID),
			zap.Int("step_index", i),
		)

		// Check if uiCase.PackageName is empty or the wrong launcher package
		if uiCase.PackageName == "" || uiCase.PackageName == "com.huawei.android.launcher" {
			zap.L().Error("Invalid Package Name from Database!",
				zap.String("case_id", fmt.Sprintf("%d", uiCase.ID)),
				zap.String("case_name", uiCase.Name),
				zap.String("package_name", uiCase.PackageName),
				zap.String("report_id", reportID),
				zap.Int("step_index", i),
			)
			// TODO: Add logic to handle this case, such as getting the package name from another source
		} else {
			zap.L().Info("Valid Package Name from Database",
				zap.String("case_id", fmt.Sprintf("%d", uiCase.ID)),
				zap.String("case_name", uiCase.Name),
				zap.String("package_name", uiCase.PackageName),
				zap.String("report_id", reportID),
				zap.Int("step_index", i),
			)
		}

		// Check if this is a launch step - case insensitive
		isLaunchStep := strings.ToLower(step.ActionName) == "launch" || strings.ToLower(actionStep.Name) == "launch"
		zap.L().Info("Is launch step check",
			zap.Bool("is_launch_step", isLaunchStep),
			zap.String("report_id", reportID),
			zap.Int("step_index", i),
		)

		// Force update package name for all steps that have action_desc containing "do(action=\"Launch\""
		isLaunchInDesc := strings.Contains(strings.ToLower(step.ActionDesc), "do(action=\"launch\"")
		zap.L().Info("Is launch in action_desc check",
			zap.Bool("is_launch_in_desc", isLaunchInDesc),
			zap.String("action_desc", step.ActionDesc),
			zap.String("report_id", reportID),
			zap.Int("step_index", i),
		)

		// Update package name for launch steps, regardless of how they're identified
		if isLaunchStep || isLaunchInDesc {
			// Always use package name from ui_cases table regardless of params
			oldPackage := ""
			if pkg, exists := actionStep.Params["package"]; exists {
				oldPackage = fmt.Sprintf("%v", pkg)
			}
			// Set actionStep.Name to Launch to ensure it's handled correctly by the runner
			actionStep.Name = "Launch"
			// Force update package name
			actionStep.Params["package"] = uiCase.PackageName
			zap.L().Info("Updated package name from ui_cases table",
				zap.String("old_package", oldPackage),
				zap.String("new_package", uiCase.PackageName),
				zap.String("action_step_name", actionStep.Name),
				zap.String("report_id", reportID),
				zap.Int("step_index", i),
			)
		}

		// Log the final state after package name update
		zap.L().Info("After package name update",
			zap.String("action_step_name", actionStep.Name),
			zap.Any("final_params", actionStep.Params),
			zap.String("report_id", reportID),
			zap.Int("step_index", i),
		)

		// Execute the step
		result, runErr := adbRunner.RunStep(ctx, actionStep)
		err = runErr

		// Get command and output from result
		if result.Output != nil {
			if cmd, ok := result.Output["adb_command"].(string); ok {
				stepRecord.AdbCommand = cmd
			}
			if out, ok := result.Output["adb_output"].(string); ok {
				output = out
			}
		}

		endTime := time.Now()
		duration := endTime.Sub(startTime).Milliseconds()
		stepRecord.EndedAt = &endTime
		stepRecord.DurationMs = duration
		stepRecord.AdbOutput = output

		if err != nil {
			// Step failed, try to recover using LLM
			stepRecord.Status = "llm_recovered"
			stepRecord.ErrorMessage = fmt.Sprintf("Execution failed: %v", err)
			stepRecord.LLMUsed = true

			// Capture current device state (screenshot)
			var screenshotBase64 string
			if drv, drvErr := device.Manager.GetDriver(deviceID); drvErr == nil {
				// Use the driver's screenshot method directly
				if screenshotBuffer, err := drv.ScreenShot(); err == nil {
					// Convert screenshot buffer to base64
					screenshotBase64 = ai.ImageToBase64(screenshotBuffer.Bytes())
				}
			}

			// Get the LLM model from the report
			var report model.TestReport
			if err := global.DB.Where("report_id = ?", reportID).First(&report).Error; err == nil {
				// Get model info
				var llmModel model.LLMModel
				if err := global.DB.First(&llmModel, report.ModelID).Error; err == nil {
					// Create LLM client
					llmClient := ai.NewLLMClient(llmModel.BaseURL, llmModel.APIKey, llmModel.Model)

					// Prepare recovery prompt
					recoveryPrompt := fmt.Sprintf("The following step failed to execute: %s\n\nCommand: %s\n\nError: %s\n\nPlease analyze the current screen and provide a recovery action.",
						step.ActionDesc, step.AdbCommand, stepRecord.ErrorMessage)

					// Call LLM for recovery
					zap.L().Info("Calling LLM for step recovery",
						zap.String("report_id", reportID),
						zap.Int("step_index", i),
						zap.String("model_name", llmModel.Name),
					)

					// Get recovery action from LLM
					recoveryAction, llmErr := llmClient.PlanAction(ctx, recoveryPrompt, screenshotBase64, nil)
					if llmErr == nil && recoveryAction != nil {
						stepRecord.LLMResponse = fmt.Sprintf("Thought: %s\nAction: %s", recoveryAction.Thought, recoveryAction.Action)

						// Create ADB runner for the device
						adbRunner := runner.NewADBRunner(deviceID)

						// Execute the recovery action
						recoveryStep := uiagent.ActionStep{
							Name:   recoveryAction.Action,
							Params: recoveryAction.Parameters,
						}

						recoveryResult, recoveryErr := adbRunner.RunStep(ctx, recoveryStep)
						if recoveryErr == nil && recoveryResult.Success {
							stepRecord.Status = "llm_recovered"
							stepRecord.ErrorMessage = fmt.Sprintf("Original error: %s\nRecovered with action: %s",
								stepRecord.ErrorMessage, recoveryAction.Action)
						} else {
							stepRecord.Status = "failed"
							stepRecord.ErrorMessage = fmt.Sprintf("Original error: %s\nRecovery failed: %v",
								stepRecord.ErrorMessage, recoveryErr)
						}
					} else {
						stepRecord.Status = "failed"
						stepRecord.ErrorMessage = fmt.Sprintf("Original error: %s\nLLM recovery failed: %v",
							stepRecord.ErrorMessage, llmErr)
					}
				}
			}
		} else {
			stepRecord.Status = "passed"
		}

		// Create step record in database
		if err := global.DB.Create(&stepRecord).Error; err != nil {
			zap.L().Error("failed to create step record", zap.Error(err))
		}

		// Sleep based on step type
		if strings.ToLower(actionStep.Name) == "launch" {
			// Sleep 5 seconds for app launch steps
			time.Sleep(5 * time.Second)
			zap.L().Info("Sleep 5 seconds for app launch step",
				zap.String("report_id", reportID),
				zap.Int("step_index", i),
			)
		} else {
			// Sleep 3 seconds for other steps
			time.Sleep(3 * time.Second)
			zap.L().Info("Sleep 3 seconds for normal step",
				zap.String("report_id", reportID),
				zap.Int("step_index", i),
			)
		}

		// Continue execution regardless of step result (recovery was attempted)
	}

	return nil
}

// StopCaseExecution stops a running case execution
func (s *CaseService) StopCaseExecution(c *gin.Context) {
	reportID := c.Param("id")
	if val, ok := runningCaseExecutions.Load(reportID); ok {
		if cancel, ok := val.(context.CancelFunc); ok {
			cancel()
			// Update status immediately to stopped
			global.DB.Model(&model.TestReport{}).Where("report_id = ?", reportID).Update("status", "stopped")
			c.JSON(http.StatusOK, gin.H{"message": "execution stopped"})
			return
		}
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": "execution not found or already finished"})
}
