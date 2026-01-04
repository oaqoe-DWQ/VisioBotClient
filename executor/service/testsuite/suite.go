package testsuite

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/lingcetech/visiobotclient/executor/service/device"
	"github.com/lingcetech/visiobotclient/executor/uiagent"
	uimodel "github.com/lingcetech/visiobotclient/executor/uiagent/model"
	"github.com/lingcetech/visiobotclient/executor/uiagent/runner"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type SuiteService struct{}

// ExecuteTestSuite runs multiple cases sequentially; each case is isolated and app is exited after each case.
func (s *SuiteService) ExecuteTestSuite(c *gin.Context) {
	var req struct {
		CaseIDs  []uint `json:"case_ids" binding:"required"`
		DeviceID string `json:"device_id" binding:"required"`
		ModelID  uint   `json:"model_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Load model
	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, req.ModelID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	// Create suite-level report (parent)
	suiteReportID := uuid.New().String()
	suiteReport := model.TestReport{
		ReportID:   suiteReportID,
		ReportType: "suite",
		SuiteName:  "suite_execution",
		DeviceID:   req.DeviceID,
		ModelName:  llmModel.Name,
		Status:     "running",
		StartedAt:  time.Now(),
	}
	if err := global.DB.Create(&suiteReport).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create suite report"})
		return
	}

	// Async run suite
	go func() {
		startSuite := time.Now()
		defer func() {
			duration := time.Since(startSuite).Milliseconds()
			now := time.Now()
			// Aggregate stats
			var totalCases, failedCases int64
			global.DB.Model(&model.TestReport{}).Where("suite_id = ? AND report_type = ?", suiteReportID, "case").Count(&totalCases)
			global.DB.Model(&model.TestReport{}).Where("suite_id = ? AND report_type = ? AND status = ?", suiteReportID, "case", "failed").Count(&failedCases)
			status := "passed"
			if failedCases > 0 {
				status = "failed"
			}
			global.DB.Model(&model.TestReport{}).Where("report_id = ?", suiteReportID).Updates(map[string]interface{}{
				"status":       status,
				"duration_ms":  duration,
				"completed_at": now,
			})
		}()

		// Prepare runner
		modelConfig := uiagent.ModelConfig{
			Provider:            llmModel.Provider,
			BaseURL:             llmModel.BaseURL,
			APIKey:              llmModel.APIKey,
			Model:               llmModel.Model,
			SupportFormatOutput: llmModel.SupportFormatOutput,
			ReasoningEffort:     llmModel.ReasoningEffort,
		}
		modelClient := uimodel.NewOpenAIClient()
		for _, caseID := range req.CaseIDs {
			// Load case
			var uiCase model.UICase
			if err := global.DB.First(&uiCase, caseID).Error; err != nil {
				zap.L().Warn("case not found, skipping", zap.Uint("case_id", uint(caseID)))
				continue
			}

			// Load case steps from database
			var steps []model.UICaseStep
			if err := global.DB.Where("case_id = ?", caseID).Order("step_index ASC").Find(&steps).Error; err != nil {
				zap.L().Error("failed to load case steps", zap.Uint("case_id", uint(caseID)), zap.Error(err))
				continue
			}

			if len(steps) == 0 {
				zap.L().Warn("case has no steps, skipping", zap.Uint("case_id", uint(caseID)))
				continue
			}

			// Create child report for this case
			childReportID := uuid.New().String()
			childReport := model.TestReport{
				ReportID:       childReportID,
				ParentReportID: suiteReportID,
				SuiteID:        suiteReportID,
				ReportType:     "case",
				CaseID:         uint(caseID),
				CaseName:       uiCase.Name,
				DeviceID:       req.DeviceID,
				ModelName:      llmModel.Name,
				Status:         "running",
				TotalSteps:     len(steps),
				StartedAt:      time.Now(),
			}
			if err := global.DB.Create(&childReport).Error; err != nil {
				zap.L().Error("failed to create child report", zap.Error(err))
				continue
			}

			// Convert steps to AdbCaseData format
			caseData := model.AdbCaseData{
				Name:        uiCase.Name,
				Description: "",
				DeviceID:    req.DeviceID,
				Steps:       make([]model.AdbCaseStep, len(steps)),
			}
			for i, step := range steps {
				caseData.Steps[i] = model.AdbCaseStep{
					Index:       step.StepIndex,
					ActionName:  step.ActionName,
					ActionDesc:  step.ActionDesc,
					AdbCommands: []string{step.AdbCommand},
					TimeoutMs:   step.TimeoutMs,
					ExpectedApp: step.ExpectedApp,
				}
			}

			// Run case
			replayRunner := runner.NewReplayRunner(req.DeviceID, modelClient, modelConfig)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			start := time.Now()
			runErr := replayRunner.RunCase(ctx, caseData, childReportID)
			duration := time.Since(start).Milliseconds()
			now := time.Now()
			if runErr != nil {
				zap.L().Error("case run failed", zap.String("report_id", childReportID), zap.Error(runErr))
			}
			// Cleanup: stop expected apps and current focused app to ensure isolation
			if drv, err := device.Manager.GetDriver(req.DeviceID); err == nil {
				if devObj := drv.GetDevice(); devObj != nil {
					if androidDev, ok := devObj.(interface {
						RunShellCommand(cmd string, args ...string) (string, error)
					}); ok {
						// 1. Stop expected apps collected from steps
						expectedPkgs := make(map[string]struct{})
						for _, st := range caseData.Steps {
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

			// Update child report stats
			status := "passed"
			errMsg := ""
			if runErr != nil {
				status = "failed"
				errMsg = runErr.Error()
			}
			var passed, failed, skipped, llmCalls int64
			global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", childReportID, "passed").Count(&passed)
			global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", childReportID, "llm_recovered").Count(&passed)
			global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", childReportID, "failed").Count(&failed)
			global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", childReportID, "skipped").Count(&skipped)
			global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND llm_used = ?", childReportID, true).Count(&llmCalls)

			global.DB.Model(&model.TestReport{}).Where("report_id = ?", childReportID).Updates(map[string]interface{}{
				"status":         status,
				"error_message":  errMsg,
				"passed_steps":   passed,
				"failed_steps":   failed,
				"skipped_steps":  skipped,
				"llm_call_count": llmCalls,
				"duration_ms":    duration,
				"completed_at":   now,
			})

			cancel()
		}
	}()

	c.JSON(http.StatusOK, gin.H{"suite_report_id": suiteReportID})
}

// CreateSuite creates a new TestSuite record
func (s *SuiteService) CreateSuite(c *gin.Context) {
	var req struct {
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
		CaseIDs     []uint `json:"case_ids"` // Optional: create steps from entire cases
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Create suite first
	suite := model.TestSuite{
		Name:        req.Name,
		Description: req.Description,
	}
	if err := global.DB.Create(&suite).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create suite"})
		return
	}

	// If CaseIDs provided, create steps from all case steps
	if len(req.CaseIDs) > 0 {
		stepIndex := 0
		for _, caseID := range req.CaseIDs {
			// Load case steps
			var steps []model.UICaseStep
			if err := global.DB.Where("case_id = ?", caseID).Order("step_index ASC").Find(&steps).Error; err != nil {
				zap.L().Error("failed to load case steps", zap.Uint("case_id", caseID), zap.Error(err))
				continue
			}

			// Create suite steps from case steps
			for _, step := range steps {
				suiteStep := model.TestSuiteStep{
					SuiteID:     suite.ID,
					StepIndex:   stepIndex,
					CaseID:      caseID,
					CaseStepID:  step.ID,
					ActionName:  step.ActionName,
					ActionDesc:  step.ActionDesc,
					AdbCommand:  step.AdbCommand,
					TimeoutMs:   step.TimeoutMs,
					ExpectedApp: step.ExpectedApp,
				}
				if err := global.DB.Create(&suiteStep).Error; err != nil {
					zap.L().Error("failed to create suite step", zap.Error(err))
					continue
				}
				stepIndex++
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"suite": suite})
}

// ListSuites lists suites with pagination
func (s *SuiteService) ListSuites(c *gin.Context) {
	page := 1
	pageSize := 20
	if p := c.Query("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v > 0 {
			page = v
		}
	}
	if ps := c.Query("page_size"); ps != "" {
		if v, err := strconv.Atoi(ps); err == nil && v > 0 {
			pageSize = v
		}
	}
	var total int64
	global.DB.Model(&model.TestSuite{}).Count(&total)
	var suites []model.TestSuite
	global.DB.Order("created_at DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&suites)
	c.JSON(http.StatusOK, gin.H{
		"suites":    suites,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetSuite returns a suite by id with its steps
func (s *SuiteService) GetSuite(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var suite model.TestSuite
	if err := global.DB.Preload("Steps", func(db *gorm.DB) *gorm.DB {
		return db.Order("step_index ASC")
	}).First(&suite, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "suite not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"suite": suite})
}

// UpdateSuite updates suite meta and case list
func (s *SuiteService) UpdateSuite(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var req struct {
		Name        string                `json:"name"`
		Description string                `json:"description"`
		Steps       []model.TestSuiteStep `json:"steps"` // Optional: update steps directly
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var suite model.TestSuite
	if err := global.DB.First(&suite, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "suite not found"})
		return
	}
	if req.Name != "" {
		suite.Name = req.Name
	}
	if req.Description != "" {
		suite.Description = req.Description
	}

	// Update steps if provided
	if len(req.Steps) > 0 {
		// Delete existing steps
		if err := global.DB.Where("suite_id = ?", id).Delete(&model.TestSuiteStep{}).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete existing steps"})
			return
		}
		// Create new steps
		for _, step := range req.Steps {
			step.SuiteID = uint(id)
			if err := global.DB.Create(&step).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create step"})
				return
			}
		}
	}

	if err := global.DB.Save(&suite).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update suite"})
		return
	}

	// Return updated suite with steps
	var updatedSuite model.TestSuite
	if err := global.DB.Preload("Steps", func(db *gorm.DB) *gorm.DB {
		return db.Order("step_index ASC")
	}).First(&updatedSuite, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load updated suite"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"suite": updatedSuite})
}

// DeleteSuite deletes a suite and its associated steps
func (s *SuiteService) DeleteSuite(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	// Delete associated steps first (cascade deletion)
	if err := global.DB.Where("suite_id = ?", id).Delete(&model.TestSuiteStep{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete suite steps"})
		return
	}

	// Delete the suite
	if err := global.DB.Delete(&model.TestSuite{}, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete suite"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// AddCaseToSuite appends a case's steps to the suite
func (s *SuiteService) AddCaseToSuite(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var req struct {
		CaseID uint `json:"case_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Load suite and get current max step index
	var suite model.TestSuite
	if err := global.DB.First(&suite, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "suite not found"})
		return
	}

	// Get current max step index in the suite
	var maxStepIndex int
	global.DB.Model(&model.TestSuiteStep{}).Where("suite_id = ?", id).Select("COALESCE(MAX(step_index), -1)").Scan(&maxStepIndex)

	// Load case steps
	var caseSteps []model.UICaseStep
	if err := global.DB.Where("case_id = ?", req.CaseID).Order("step_index ASC").Find(&caseSteps).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load case steps"})
		return
	}

	if len(caseSteps) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "case has no steps"})
		return
	}

	// Add each case step to the suite
	for _, caseStep := range caseSteps {
		maxStepIndex++
		suiteStep := model.TestSuiteStep{
			SuiteID:     uint(id),
			StepIndex:   maxStepIndex,
			CaseID:      req.CaseID,
			CaseStepID:  caseStep.ID,
			ActionName:  caseStep.ActionName,
			ActionDesc:  caseStep.ActionDesc,
			AdbCommand:  caseStep.AdbCommand,
			TimeoutMs:   caseStep.TimeoutMs,
			ExpectedApp: caseStep.ExpectedApp,
		}
		if err := global.DB.Create(&suiteStep).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to add case step"})
			return
		}
	}

	// Return updated suite with steps
	var updatedSuite model.TestSuite
	if err := global.DB.Preload("Steps", func(db *gorm.DB) *gorm.DB {
		return db.Order("step_index ASC")
	}).First(&updatedSuite, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load updated suite"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"suite": updatedSuite})
}

// RemoveCaseFromSuite removes all steps from a case in the suite
func (s *SuiteService) RemoveCaseFromSuite(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var req struct {
		CaseID uint `json:"case_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Delete all suite steps belonging to this case
	if err := global.DB.Where("suite_id = ? AND case_id = ?", id, req.CaseID).Delete(&model.TestSuiteStep{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to remove case steps"})
		return
	}

	// Reorder remaining steps to maintain continuous step indices
	var remainingSteps []model.TestSuiteStep
	if err := global.DB.Where("suite_id = ?", id).Order("step_index ASC").Find(&remainingSteps).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load remaining steps"})
		return
	}

	// Update step indices to be continuous
	for i, step := range remainingSteps {
		if step.StepIndex != i {
			step.StepIndex = i
			global.DB.Save(&step)
		}
	}

	// Return updated suite with steps
	var updatedSuite model.TestSuite
	if err := global.DB.Preload("Steps", func(db *gorm.DB) *gorm.DB {
		return db.Order("step_index ASC")
	}).First(&updatedSuite, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load updated suite"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"suite": updatedSuite})
}

// ExecuteSuiteByID executes a stored suite by its id using the new TestSuiteStep structure
func (s *SuiteService) ExecuteSuiteByID(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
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

	// Load suite with its steps
	var suite model.TestSuite
	if err := global.DB.Preload("Steps", func(db *gorm.DB) *gorm.DB {
		return db.Order("step_index ASC")
	}).First(&suite, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "suite not found"})
		return
	}

	if len(suite.Steps) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "suite has no steps"})
		return
	}

	// Load model
	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, req.ModelID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "model not found"})
		return
	}

	// Create suite-level report (parent)
	suiteReportID := uuid.New().String()
	suiteReport := model.TestReport{
		ReportID:   suiteReportID,
		ReportType: "suite",
		SuiteName:  suite.Name,
		DeviceID:   req.DeviceID,
		ModelName:  llmModel.Name,
		Status:     "running",
		StartedAt:  time.Now(),
	}
	if err := global.DB.Create(&suiteReport).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create suite report"})
		return
	}

	go func() {
		startSuite := time.Now()
		defer func() {
			duration := time.Since(startSuite).Milliseconds()
			now := time.Now()
			var totalCases, failedCases int64
			global.DB.Model(&model.TestReport{}).Where("suite_id = ? AND report_type = ?", suiteReportID, "case").Count(&totalCases)
			global.DB.Model(&model.TestReport{}).Where("suite_id = ? AND report_type = ? AND status = ?", suiteReportID, "case", "failed").Count(&failedCases)
			status := "passed"
			if failedCases > 0 {
				status = "failed"
			}
			global.DB.Model(&model.TestReport{}).Where("report_id = ?", suiteReportID).Updates(map[string]interface{}{
				"status":       status,
				"duration_ms":  duration,
				"completed_at": now,
			})
		}()

		modelConfig := uiagent.ModelConfig{
			Provider:            llmModel.Provider,
			BaseURL:             llmModel.BaseURL,
			APIKey:              llmModel.APIKey,
			Model:               llmModel.Model,
			SupportFormatOutput: llmModel.SupportFormatOutput,
			ReasoningEffort:     llmModel.ReasoningEffort,
		}
		modelClient := uimodel.NewOpenAIClient()

		// Create a single caseData from suite steps for execution
		caseData := model.AdbCaseData{
			Name:        suite.Name,
			Description: suite.Description,
			DeviceID:    req.DeviceID,
			Steps:       make([]model.AdbCaseStep, len(suite.Steps)),
		}

		// Convert suite steps to AdbCaseStep format
		for i, step := range suite.Steps {
			caseData.Steps[i] = model.AdbCaseStep{
				Index:       step.StepIndex,
				ActionName:  step.ActionName,
				ActionDesc:  step.ActionDesc,
				AdbCommands: []string{step.AdbCommand},
				TimeoutMs:   step.TimeoutMs,
				ExpectedApp: step.ExpectedApp,
			}
		}

		// Create child report for this suite execution
		childReportID := uuid.New().String()
		childReport := model.TestReport{
			ReportID:       childReportID,
			ParentReportID: suiteReportID,
			SuiteID:        suiteReportID,
			ReportType:     "case",
			CaseID:         uint(id),
			CaseName:       suite.Name,
			DeviceID:       req.DeviceID,
			ModelName:      llmModel.Name,
			Status:         "running",
			TotalSteps:     len(suite.Steps),
			StartedAt:      time.Now(),
		}
		if err := global.DB.Create(&childReport).Error; err != nil {
			zap.L().Error("failed to create child report", zap.Error(err))
			return
		}

		// Execute the suite steps
		replayRunner := runner.NewReplayRunner(req.DeviceID, modelClient, modelConfig)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		start := time.Now()
		runErr := replayRunner.RunCase(ctx, caseData, childReportID)
		duration := time.Since(start).Milliseconds()
		now := time.Now()
		if runErr != nil {
			zap.L().Error("suite run failed", zap.String("report_id", childReportID), zap.Error(runErr))
		}

		// Cleanup: stop expected apps and current focused app to ensure isolation
		if drv, err := device.Manager.GetDriver(req.DeviceID); err == nil {
			if devObj := drv.GetDevice(); devObj != nil {
				if androidDev, ok := devObj.(interface {
					RunShellCommand(cmd string, args ...string) (string, error)
				}); ok {
					// 1. Stop expected apps collected from steps
					expectedPkgs := make(map[string]struct{})
					for _, st := range caseData.Steps {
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

		// Update child report stats
		status := "passed"
		errMsg := ""
		if runErr != nil {
			status = "failed"
			errMsg = runErr.Error()
		}
		var passed, failed, skipped, llmCalls int64
		global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", childReportID, "passed").Count(&passed)
		global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", childReportID, "llm_recovered").Count(&passed)
		global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", childReportID, "failed").Count(&failed)
		global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND status = ?", childReportID, "skipped").Count(&skipped)
		global.DB.Model(&model.TestReportStep{}).Where("report_id = ? AND llm_used = ?", childReportID, true).Count(&llmCalls)

		global.DB.Model(&model.TestReport{}).Where("report_id = ?", childReportID).Updates(map[string]interface{}{
			"status":         status,
			"error_message":  errMsg,
			"passed_steps":   passed,
			"failed_steps":   failed,
			"skipped_steps":  skipped,
			"llm_call_count": llmCalls,
			"duration_ms":    duration,
			"completed_at":   now,
		})

		cancel()
	}()

	c.JSON(http.StatusOK, gin.H{"suite_report_id": suiteReportID})
}
