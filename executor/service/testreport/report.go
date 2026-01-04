package testreport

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
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/lingcetech/visiobotclient/executor/service/device"
	"github.com/lingcetech/visiobotclient/executor/uiagent"
	"github.com/lingcetech/visiobotclient/executor/uiagent/runner"
	"go.uber.org/zap"
)

type TestReportService struct{}

var (
	runningExecutions sync.Map // map[string]context.CancelFunc
)

// ExecuteTestCase runs a test case (ADB replay)
func (s *TestReportService) ExecuteTestCase(c *gin.Context) {
	caseIDStr := c.Param("id")
	caseID, err := strconv.ParseUint(caseIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid case id"})
		return
	}

	var req struct {
		DeviceID string `json:"device_id" binding:"required"`
		ModelID  uint   `json:"model_id" binding:"required"` // For recovery LLM
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 1. Load Case
	var uiCase model.UICase
	if err := global.DB.First(&uiCase, caseID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "case not found"})
		return
	}

	// 2. Load Model
	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, req.ModelID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	// 3. Load Case Steps from Database
	var steps []model.UICaseStep
	if err := global.DB.Where("case_id = ?", caseID).Order("step_index ASC").Find(&steps).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load case steps"})
		return
	}

	if len(steps) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "case has no steps"})
		return
	}

	// 4. Create Report Record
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
		StartedAt:        time.Now(),
	}
	if err := global.DB.Create(&report).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create report record"})
		return
	}

	// 5. Start Async Execution
	go func() {
		// Run
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		// Store cancel function
		runningExecutions.Store(reportID, cancel)

		defer func() {
			cancel()
			runningExecutions.Delete(reportID)
		}()

		start := time.Now()
		runErr := executeCaseSteps(ctx, steps, uiCase, req.DeviceID, reportID)
		duration := time.Since(start).Milliseconds()
		now := time.Now()

		// Cleanup: stop expected apps and current focused app
		if drv, drvErr := device.Manager.GetDriver(req.DeviceID); drvErr == nil {
			if devObj := drv.GetDevice(); devObj != nil {
				if androidDev, ok := devObj.(interface {
					RunShellCommand(cmd string, args ...string) (string, error)
				}); ok {
					// 1. Stop expected apps collected from steps
					expectedPkgs := make(map[string]struct{})
					for _, st := range steps {
						if st.ExpectedApp != "" {
							expectedPkgs[st.ExpectedApp] = struct{}{}
						}
					}
					for pkg := range expectedPkgs {
						_, _ = androidDev.RunShellCommand("am", "force-stop", pkg)
					}

					// 2. Stop current focused app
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

		// Update Report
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
		passed += recovered // Recovered counts as passed for the task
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

		zap.L().Info("test case execution finished",
			zap.String("report_id", reportID),
			zap.String("status", status),
		)
	}()

	c.JSON(http.StatusOK, gin.H{
		"message":   "execution started",
		"report_id": reportID,
	})
}

// StopExecution stops a running test report
func (s *TestReportService) StopExecution(c *gin.Context) {
	reportID := c.Param("id")
	if val, ok := runningExecutions.Load(reportID); ok {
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

// ListReports returns list of reports
func (s *TestReportService) ListReports(c *gin.Context) {
	pageStr := c.DefaultQuery("page", "1")
	pageSizeStr := c.DefaultQuery("page_size", "20")
	page, _ := strconv.Atoi(pageStr)
	pageSize, _ := strconv.Atoi(pageSizeStr)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}

	var total int64
	global.DB.Model(&model.TestReport{}).Count(&total)

	var reports []model.TestReport
	if err := global.DB.Order("created_at DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&reports).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"reports":   reports,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetReport returns report details with steps
func (s *TestReportService) GetReport(c *gin.Context) {
	reportID := c.Param("id")

	var report model.TestReport
	if err := global.DB.Where("report_id = ?", reportID).First(&report).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "report not found"})
		return
	}

	var steps []model.TestReportStep
	if err := global.DB.Where("report_id = ?", reportID).Order("step_index ASC").Find(&steps).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load steps"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"report": report,
		"steps":  steps,
	})
}

// DeleteReport deletes a report
func (s *TestReportService) DeleteReport(c *gin.Context) {
	reportID := c.Param("id")

	tx := global.DB.Begin()
	if err := tx.Where("report_id = ?", reportID).Delete(&model.TestReportStep{}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete steps"})
		return
	}
	if err := tx.Where("report_id = ?", reportID).Delete(&model.TestReport{}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete report"})
		return
	}
	tx.Commit()

	c.JSON(http.StatusOK, gin.H{"message": "report deleted"})
}

// executeCaseSteps executes the case steps from database and records them in test report
func executeCaseSteps(ctx context.Context, steps []model.UICaseStep, uiCase model.UICase, deviceID, reportID string) error {
	// Create ADB runner for the device
	adbRunner := runner.NewADBRunner(deviceID)

	for i, step := range steps {
		select {
		case <-ctx.Done():
			// Execution was cancelled
			return ctx.Err()
		default:
		}

		// Convert UICaseStep to ActionStep for ADBRunner
		actionStep := uiagent.ActionStep{
			Name:   step.ActionName,
			Params: make(map[string]interface{}),
		}

		// Parse ADB command or action description to extract parameters
		err := parseADBCommandToParams(step.AdbCommand, step.ActionDesc, &actionStep.Params)
		if err != nil {
			// Record failed step
			endTime := time.Now()
			stepRecord := model.TestReportStep{
				ReportID:     reportID,
				StepIndex:    i,
				ActionName:   step.ActionName,
				ActionDesc:   step.ActionDesc,
				AdbCommand:   step.AdbCommand,
				Status:       "failed",
				ErrorMessage: fmt.Sprintf("failed to parse command: %v", err),
				StartedAt:    time.Now(),
				EndedAt:      &endTime,
				DurationMs:   0,
			}
			global.DB.Create(&stepRecord)
			continue
		}

		// If action is "Launch", get package name from ui_cases table
		if step.ActionName == "Launch" {
			if pkg, exists := actionStep.Params["package"]; exists && pkg == "" {
				// Get package name from ui_cases table
				actionStep.Params["package"] = uiCase.PackageName
			}
		}

		startTime := time.Now()

		// Execute the step
		result, err := adbRunner.RunStep(ctx, actionStep)

		endTime := time.Now()
		duration := endTime.Sub(startTime).Milliseconds()

		// Convert result to step record
		stepRecord := model.TestReportStep{
			ReportID:   reportID,
			StepIndex:  i,
			ActionName: step.ActionName,
			ActionDesc: step.ActionDesc,
			AdbCommand: step.AdbCommand,
			StartedAt:  startTime,
			EndedAt:    &endTime,
			DurationMs: duration,
		}

		if err != nil || !result.Success {
			stepRecord.Status = "failed"
			stepRecord.ErrorMessage = err.Error()
			if result.Error != "" {
				stepRecord.ErrorMessage = result.Error
			}
		} else {
			stepRecord.Status = "passed"
		}

		// Add ADB output if available
		if result.Output != nil {
			// Convert output map to string for storage
			if outputStr, ok := result.Output["output"].(string); ok {
				stepRecord.AdbOutput = outputStr
			}
		}

		// Add screenshot if available (check for screenshot in output)
		if result.Output != nil {
			if screenshotPath, ok := result.Output["screenshot"].(string); ok {
				stepRecord.ScreenshotURL = screenshotPath
			}
		}

		// Create step record in database
		if err := global.DB.Create(&stepRecord).Error; err != nil {
			zap.L().Error("failed to create step record", zap.Error(err))
		}

		// Stop execution if step failed and we don't have recovery logic
		if err != nil && !strings.Contains(strings.ToLower(step.ActionName), "wait") {
			return fmt.Errorf("step %d failed: %v", i, err)
		}
	}

	return nil
}

// parseADBCommandToParams parses ADB command string or action description and extracts parameters for ActionStep
func parseADBCommandToParams(command string, actionDesc string, params *map[string]interface{}) error {
	// First try to parse as ADB command
	if command != "" {
		return parseADBCommandString(command, params)
	}

	// If no ADB command, try to parse from action description
	if actionDesc != "" {
		return parseActionDescription(actionDesc, params)
	}

	return fmt.Errorf("empty command and description")
}

// parseADBCommandString parses traditional ADB command string
func parseADBCommandString(command string, params *map[string]interface{}) error {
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
func parseActionDescription(actionDesc string, params *map[string]interface{}) error {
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

	// Parse parameters from do() content
	// Format: action="Tap", element=[880,85] or text="some text", package="com.example.app"
	parts := strings.Split(doContent, ",")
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
			// Action type is handled by the caller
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
