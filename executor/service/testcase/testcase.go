package testcase

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/model"
	"go.uber.org/zap"
)

type TestCaseService struct{}

// CreateFromTask creates a new test case from a completed task
func (s *TestCaseService) CreateFromTask(c *gin.Context) {
	taskID := c.Param("taskId")
	var req struct {
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 1. Get task info
	var task model.UIAgentTask
	if err := global.DB.Where("task_id = ?", taskID).First(&task).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	// 2. Get task steps
	var steps []model.UIAgentStep
	if err := global.DB.Where("task_id = ? AND success = ?", taskID, true).Order("step_index ASC").Find(&steps).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load steps"})
		return
	}

	if len(steps) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "task has no successful steps"})
		return
	}

	// 3. Build ADB steps
	var adbSteps []model.AdbCaseStep
	for _, step := range steps {
		// Split multiple commands if connected by &&
		commands := strings.Split(step.AdbCommand, " && ")
		if step.AdbCommand == "" {
			commands = []string{}
		}

		adbStep := model.AdbCaseStep{
			Index:       step.StepIndex,
			ActionName:  step.ActionName,
			ActionDesc:  step.Message,
			AdbCommands: commands,
			TimeoutMs:   2000, // Default timeout
		}

		// Extract package name for Launch action if possible
		if strings.ToLower(step.ActionName) == "launch" {
			var params map[string]interface{}
			if err := json.Unmarshal([]byte(step.ActionParams), &params); err == nil {
				if pkg, ok := params["package"].(string); ok {
					adbStep.ExpectedApp = pkg
				}
			}
		}

		adbSteps = append(adbSteps, adbStep)
	}

	if len(adbSteps) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no executable ADB steps found in task"})
		return
	}

	// 5. Determine package name - use task.PackageName if valid, otherwise extract from steps
	packageName := task.PackageName
	// If task.PackageName is empty or launcher, try to extract from steps
	if packageName == "" || packageName == "com.huawei.android.launcher" {
		// Iterate through steps to find launch action with valid package
		for _, step := range steps {
			if strings.ToLower(step.ActionName) == "launch" {
				var params map[string]interface{}
				if err := json.Unmarshal([]byte(step.ActionParams), &params); err == nil {
					if pkg, ok := params["package"].(string); ok && pkg != "" && pkg != "com.huawei.android.launcher" {
						packageName = pkg
						zap.L().Info("Extracted package name from launch step", zap.String("package_name", packageName), zap.String("task_id", taskID))
						break
					}
				}
			}
		}
	}

	// Save to database (UICase)
	uiCase := model.UICase{
		Name:        req.Name,
		PackageName: packageName, // Use extracted or task package name
		Format:      "adb_json",
		DeviceID:    task.DeviceID,
		Tags:        "auto-generated",
		Remarks:     req.Description,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := global.DB.Create(&uiCase).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save case to database"})
		return
	}

	// 6. Save steps to ui_cases_step table
	for _, adbStep := range adbSteps {
		uiCaseStep := model.UICaseStep{
			CaseID:      uiCase.ID,
			StepIndex:   adbStep.Index,
			ActionName:  adbStep.ActionName,
			ActionDesc:  adbStep.ActionDesc,
			AdbCommand:  strings.Join(adbStep.AdbCommands, " && "),
			TimeoutMs:   adbStep.TimeoutMs,
			ExpectedApp: adbStep.ExpectedApp,
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		}

		if err := global.DB.Create(&uiCaseStep).Error; err != nil {
			// Clean up if step insert fails
			global.DB.Delete(&uiCase)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save case steps to database"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "test case created successfully",
		"case":    uiCase,
	})
}
