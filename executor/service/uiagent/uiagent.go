package uiagent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lingcetech/lingce/httprunner/uixt"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/llm"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/lingcetech/visiobotclient/executor/service/device"
	"github.com/lingcetech/visiobotclient/executor/uiagent"
	"github.com/lingcetech/visiobotclient/executor/uiagent/adb"
	"github.com/lingcetech/visiobotclient/executor/uiagent/platformmanager"
	"github.com/lingcetech/visiobotclient/executor/uiagent/runner"
	"github.com/lingcetech/visiobotclient/executor/websocket"
	"go.uber.org/zap"
)

type UIAgentService struct{}

// runningTasks tracks running tasks with their cancel functions
var runningTasks = struct {
	mu    sync.RWMutex
	tasks map[string]context.CancelFunc
}{
	tasks: make(map[string]context.CancelFunc),
}

// RunUIAgentRequest represents a request to run UI agent
type RunUIAgentRequest struct {
	Task            string `json:"task" binding:"required"`      // Natural language task description
	DeviceID        string `json:"device_id" binding:"required"` // Device serial number
	ModelID         uint   `json:"model_id" binding:"required"`  // LLM model ID from database
	MaxSteps        int    `json:"max_steps,omitempty"`          // Maximum steps (default: 30)
	Lang            string `json:"lang,omitempty"`               // Language: "zh" or "en" (default: "zh")
	UseMCP          bool   `json:"use_mcp,omitempty"`            // Whether to execute actions via MCP (legacy) instead of direct calls
	ReasoningEffort string `json:"reasoning_effort,omitempty"`   // Reasoning effort: "", "minimal", "low", "medium", "high"
	Stream          bool   `json:"stream,omitempty"`             // Whether to use streaming output (default: false)
	RunnerType      string `json:"runner_type,omitempty"`        // Runner type: "adb" or "httprunner" (default: "adb")
	UseTaskPlanning bool   `json:"use_task_planning,omitempty"`  // Whether to use task decomposition planning (default: false)
}

// RunUIAgentResponse represents the response from running UI agent
type RunUIAgentResponse struct {
	TaskID  string              `json:"task_id"` // Unique task ID
	Result  *uiagent.StepResult `json:"result"`  // Final result
	Message string              `json:"message"` // Human-readable message
	Log     *uiagent.RunLog     `json:"log"`     // Execution log
	Error   string              `json:"error,omitempty"`
}

// RunUIAgent runs the UI agent to complete a task
func (s *UIAgentService) RunUIAgent(c *gin.Context) {
	var req RunUIAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Configure uixt execution mode per request (default false = direct)
	uixt.SetUseMCPExecution(req.UseMCP)

	// Set defaults
	if req.MaxSteps <= 0 {
		req.MaxSteps = 30
	}
	if req.Lang == "" {
		req.Lang = "zh"
	}

	// Load model from database
	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, req.ModelID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("model not found: %v", err)})
		return
	}

	// Get device driver
	driver, err := device.Manager.GetDriver(req.DeviceID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("device not connected: %v", err)})
		return
	}

	// Generate task ID
	taskID := uuid.New().String()
	zap.L().Info("starting ui-agent task", zap.String("task_id", taskID), zap.String("task", req.Task))

	// Determine models for planning and execution
	planningModel := llmModel // Default to same model
	executionModel := llmModel

	// Handle first call model logic for task planning
	if req.UseTaskPlanning {
		if llmModel.IsFirstCallModel {
			// Use this model for both planning and execution
			planningModel = llmModel
			executionModel = llmModel
			zap.L().Info("using first call model for both planning and execution",
				zap.String("model", llmModel.Name))
		} else {
			// Try to find the designated first call model for planning
			var firstCallModel model.LLMModel
			if err := global.DB.Where("is_first_call_model = ?", true).First(&firstCallModel).Error; err == nil {
				planningModel = firstCallModel
				executionModel = llmModel
				zap.L().Info("using separate models for planning and execution",
					zap.String("planning_model", firstCallModel.Name),
					zap.String("execution_model", llmModel.Name))
			} else {
				zap.L().Warn("no first call model found, using same model for planning and execution")
				planningModel = llmModel
				executionModel = llmModel
			}
		}
	} else {
		// Not using task planning, use the selected model for everything
		planningModel = llmModel
		executionModel = llmModel
	}

	// Apply reasoning_effort from request if provided
	if req.ReasoningEffort != "" {
		executionModel = model.LLMModel{
			ID:                  executionModel.ID,
			CreatedAt:           executionModel.CreatedAt,
			UpdatedAt:           executionModel.UpdatedAt,
			DeletedAt:           executionModel.DeletedAt,
			Name:                executionModel.Name,
			Provider:            executionModel.Provider,
			BaseURL:             executionModel.BaseURL,
			APIKey:              executionModel.APIKey,
			Model:               executionModel.Model,
			SupportFormatOutput: executionModel.SupportFormatOutput,
			ReasoningEffort:     req.ReasoningEffort,
			IsFirstCallModel:    executionModel.IsFirstCallModel,
		}
	}

	// Set default runner type
	runnerType := req.RunnerType
	if runnerType == "" {
		runnerType = "adb" // Default to ADB
	}

	// Create agent (now returns LangChainAgent via adapter)
	agentInstance, err := s.createAgent(req.DeviceID, &executionModel, req.MaxSteps, req.Lang, req.Stream, runnerType, req.UseTaskPlanning, driver)
	if err != nil {
		zap.L().Error("failed to create agent", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("create agent: %v", err)})
		return
	}

	// Get current app package name
	currentApp, err := adb.GetCurrentApp(req.DeviceID)
	if err != nil {
		zap.L().Warn("failed to get current app", zap.Error(err))
		currentApp = ""
	}
	zap.L().Info("detected current app", zap.String("package_name", currentApp), zap.String("device_id", req.DeviceID))

	// Create initial task record in database
	task := &model.UIAgentTask{
		TaskID:      taskID,
		DeviceID:    req.DeviceID,
		ModelID:     req.ModelID,
		UserPrompt:  req.Task,
		PackageName: currentApp,
		Status:      "running",
		StartedAt:   time.Now(),
	}
	if err := global.DB.Create(task).Error; err != nil {
		zap.L().Warn("failed to create task record", zap.Error(err))
	}

	// Create context with cancel function for stopping
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)

	// Register task for stopping
	runningTasks.mu.Lock()
	runningTasks.tasks[taskID] = cancel
	runningTasks.mu.Unlock()

	// Run agent in background (async)
	zap.L().Info("starting agent goroutine", zap.String("task_id", taskID))
	go func() {
		zap.L().Info("agent goroutine started", zap.String("task_id", taskID))
		defer func() {
			// Unregister task when done
			runningTasks.mu.Lock()
			delete(runningTasks.tasks, taskID)
			runningTasks.mu.Unlock()
			cancel()
			zap.L().Info("agent goroutine finished", zap.String("task_id", taskID))
		}()

		// Set task ID for interaction records
		if agentWithTaskID, ok := agentInstance.(interface{ SetTaskID(string) }); ok {
			agentWithTaskID.SetTaskID(taskID)
		}

		// Handle task planning if enabled
		var planSteps []string
		if req.UseTaskPlanning {
			zap.L().Info("performing task planning", zap.String("task_id", taskID))

			// Create planning agent with planning model
			planningAgent, planErr := s.createAgent(req.DeviceID, &planningModel, 1, req.Lang, false, runnerType, false, driver)
			if planErr != nil {
				zap.L().Error("failed to create planning agent", zap.Error(planErr))
				// Continue with execution agent without planning
			} else {
				// Set task ID for planning agent
				if planningAgentWithTaskID, ok := planningAgent.(interface{ SetTaskID(string) }); ok {
					planningAgentWithTaskID.SetTaskID(taskID)
				}

				// Call PlanTask
				if planningAgentWithPlanTask, ok := planningAgent.(interface {
					PlanTask(ctx context.Context, task string) (*llm.PlanTaskResult, error)
				}); ok {
					planResult, planErr := planningAgentWithPlanTask.PlanTask(ctx, req.Task)
					if planErr != nil {
						zap.L().Error("task planning failed", zap.Error(planErr))
						// Continue with original task as single step
						planSteps = []string{req.Task}
					} else {
						planSteps = planResult.Steps
						zap.L().Info("task planning completed", zap.Int("step_count", len(planSteps)), zap.Strings("steps", planSteps))

						// Save PlanTask LLM interaction record
						if planResult.Interaction != nil {
							interactionRecord := &model.LLMInteraction{
								TaskID:      taskID,
								StepIndex:   planResult.Interaction.StepIndex,
								ModelID:     planningModel.ID,
								RequestType: "plan",
								Request:     string(mustMarshalJSON(planResult.Interaction.RequestData)),
								Response:    string(mustMarshalJSON(planResult.Interaction.ResponseData)),
								RawResponse: planResult.Interaction.ResponseData["raw_response"].(string),
								LatencyMs:   planResult.Interaction.LatencyMs,
							}
							if err := global.DB.Create(interactionRecord).Error; err != nil {
								zap.L().Warn("failed to save PlanTask interaction record", zap.Error(err))
							} else {
								zap.L().Info("PlanTask interaction record saved", zap.Uint("record_id", interactionRecord.ID))
							}
						}
					}
				} else {
					zap.L().Warn("planning agent does not support PlanTask method")
					planSteps = []string{req.Task}
				}
			}
		}

		// Set plan steps in execution agent if available
		if len(planSteps) > 0 {
			if agentWithPlanSteps, ok := agentInstance.(interface{ SetPlanSteps([]string) }); ok {
				agentWithPlanSteps.SetPlanSteps(planSteps)
			}
		}

		// Broadcast task start event
		taskStartPayload := map[string]interface{}{
			"task": req.Task,
		}

		// Add plan steps to start event if available
		if len(planSteps) > 0 {
			taskStartPayload["plan_steps"] = planSteps
			taskStartPayload["use_task_planning"] = true
		}

		websocket.BroadcastEvent(taskID, &model.TaskEvent{
			Type:      model.EventTypeTaskStart,
			Timestamp: time.Now(),
			TaskID:    taskID,
			Payload:   taskStartPayload,
		})

		// Execute agent
		zap.L().Info("calling agentInstance.Run", zap.String("task_id", taskID), zap.String("task", req.Task))
		result, err := agentInstance.Run(ctx, req.Task)
		zap.L().Info("agentInstance.Run returned", zap.String("task_id", taskID), zap.Bool("has_error", err != nil))

		// Extract plan steps from agent log (for task planning mode)
		var planStepsJSON string
		var extractedPlanSteps []string
		if agentLog := agentInstance.GetLog(); agentLog != nil {
			if pSteps, ok := agentLog.Variables["plan_steps"]; ok {
				if steps, ok := pSteps.([]string); ok {
					planStepsBytes, _ := json.Marshal(steps)
					planStepsJSON = string(planStepsBytes)
					extractedPlanSteps = steps
				}
			}
		}

		// Broadcast plan steps for task planning mode
		if req.UseTaskPlanning && len(extractedPlanSteps) > 0 {
			websocket.BroadcastEvent(taskID, &model.TaskEvent{
				Type:      "task_plan_ready",
				Timestamp: time.Now(),
				TaskID:    taskID,
				Payload: map[string]interface{}{
					"plan_steps": extractedPlanSteps,
				},
			})
		}

		// Execute cleanup steps (exit app and restore keyboard) after task completes
		agentInstance.ExecuteCleanupSteps(ctx)

		// Update task status in database
		endTime := time.Now()
		updates := map[string]interface{}{
			"completed_at": &endTime,
		}

		// Update plan steps if available
		if planStepsJSON != "" {
			updates["plan_steps"] = planStepsJSON
		}
		if err != nil {
			updates["status"] = "failed"
			updates["error"] = err.Error()
			zap.L().Error("agent execution failed", zap.Error(err), zap.String("task_id", taskID))
		} else if result != nil && result.Success {
			updates["status"] = "completed"
			zap.L().Info("agent execution completed", zap.String("task_id", taskID), zap.Bool("success", true))
		} else {
			updates["status"] = "failed"
			if result != nil && result.Err != nil {
				updates["error"] = result.Err.Error()
			}
			zap.L().Info("agent execution completed", zap.String("task_id", taskID), zap.Bool("success", false))
		}
		if dbErr := global.DB.Model(&model.UIAgentTask{}).Where("task_id = ?", taskID).Updates(updates).Error; dbErr != nil {
			zap.L().Warn("failed to update task status", zap.Error(dbErr))
		}

		// Broadcast task end event
		websocket.BroadcastEvent(taskID, &model.TaskEvent{
			Type:      model.EventTypeTaskEnd,
			Timestamp: time.Now(),
			TaskID:    taskID,
			Payload: map[string]interface{}{
				"success": result != nil && result.Success,
				"error": func() string {
					if err != nil {
						return err.Error()
					}
					return ""
				}(),
			},
		})
	}()

	// Return immediately with task ID
	c.JSON(http.StatusOK, RunUIAgentResponse{
		TaskID:  taskID,
		Message: "Task started, connect to WebSocket for real-time updates",
	})
}

// StepUIAgent executes a single step of the UI agent
func (s *UIAgentService) StepUIAgent(c *gin.Context) {
	var req RunUIAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Configure uixt execution mode per request (default false = direct)
	uixt.SetUseMCPExecution(req.UseMCP)

	// Load model
	var llmModel model.LLMModel
	if err := global.DB.First(&llmModel, req.ModelID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("model not found: %v", err)})
		return
	}

	// Get device driver
	driver, err := device.Manager.GetDriver(req.DeviceID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("device not connected: %v", err)})
		return
	}

	// Set default runner type
	runnerType := req.RunnerType
	if runnerType == "" {
		runnerType = "adb" // Default to ADB
	}

	// Create agent
	baseAgent, err := s.createAgent(req.DeviceID, &llmModel, req.MaxSteps, req.Lang, req.Stream, runnerType, req.UseTaskPlanning, driver)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("create agent: %v", err)})
		return
	}

	// Execute single step
	ctx := c.Request.Context()
	stepResult, err := baseAgent.Step(ctx, req.Task)
	if err != nil {
		c.JSON(http.StatusOK, RunUIAgentResponse{
			Result:  stepResult,
			Message: fmt.Sprintf("Step failed: %v", err),
			Log:     stepResult.Log,
			Error:   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, RunUIAgentResponse{
		Result:  stepResult,
		Message: stepResult.Message,
		Log:     stepResult.Log,
	})
}

// UIAgent defines the interface for UI automation agent.
type UIAgent interface {
	Run(ctx context.Context, task string) (*uiagent.StepResult, error)
	Step(ctx context.Context, task string) (*uiagent.StepResult, error)
	PlanTask(ctx context.Context, task string) (*llm.PlanTaskResult, error)
	PlanStepActions(ctx context.Context, step string) (*llm.PlanStepActionsResult, error)
	Reset()
	GetLog() *llm.RunLog
	SetTaskID(taskID string)
	GetPlanSteps() []string
	SetPlanSteps(steps []string)
	ExecuteCleanupSteps(ctx context.Context) // Cleanup: exit app and restore keyboard
}

// createAgent creates a UI agent instance from model and device using langchaingo.
func (s *UIAgentService) createAgent(deviceID string, llmModel *model.LLMModel, maxSteps int, lang string, stream bool, runnerType string, useTaskPlanning bool, driver uixt.IDriver) (UIAgent, error) {
	// Create runner based on runner type
	var uiRunner runner.UIRunner
	switch runnerType {
	case "httprunner", "hrp":
		uiRunner = runner.NewHRPRunner()
		zap.L().Info("using HRPRunner", zap.String("device_id", deviceID))
	default:
		// Default to ADB runner
		uiRunner = runner.NewADBRunner(deviceID)
		zap.L().Info("using ADBRunner", zap.String("device_id", deviceID))
	}

	// Create platform via platform manager
	platform, err := platformmanager.GetPlatform("android", deviceID, uiRunner)
	if err != nil {
		zap.L().Error("failed to create platform", zap.Error(err))
		return nil, err
	}
	platform.SetDriver(driver) // Set driver for screenshot capture

	// Create adapters for the new langchaingo agent
	runnerAdapter := llm.NewRunnerAdapter(uiRunner)
	runnerAdapter.SetDeviceID(deviceID)
	platformAdapter := llm.NewPlatformAdapter(platform)
	platformAdapter.SetDeviceID(deviceID)

	// Create agent config for langchaingo
	agentConfig := llm.AgentConfig{
		BaseURL:         llmModel.BaseURL,
		APIKey:          llmModel.APIKey,
		Model:           llmModel.Model,
		DeviceID:        deviceID,
		Lang:            lang,
		MaxSteps:        maxSteps,
		Stream:          stream,
		UseTaskPlanning: useTaskPlanning,
	}

	// Create new agent via adapter (supports both task planning and langchain modes)
	agentInstance, err := llm.NewAgentAdapter(agentConfig, runnerAdapter, platformAdapter)
	if err != nil {
		zap.L().Error("failed to create agent", zap.Error(err))
		return nil, err
	}

	agentType := "langchain"
	if useTaskPlanning {
		agentType = "task_planning"
	}

	zap.L().Info("created agent",
		zap.String("agent_type", agentType),
		zap.String("device_id", deviceID),
		zap.String("model", llmModel.Model),
		zap.Int("max_steps", maxSteps),
	)

	return agentInstance, nil
}

// ListTasks returns a list of UI agent tasks
func (s *UIAgentService) ListTasks(c *gin.Context) {
	// Pagination params
	pageStr := c.DefaultQuery("page", "1")
	pageSizeStr := c.DefaultQuery("page_size", "20")

	page, err := strconv.Atoi(pageStr)
	if err != nil || page <= 0 {
		page = 1
	}
	pageSize, err := strconv.Atoi(pageSizeStr)
	if err != nil || pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	// Filter params
	keyword := c.Query("keyword")    // fuzzy search on user_prompt
	deviceID := c.Query("device_id") // exact match on device_id
	status := c.Query("status")      // exact match on status

	db := global.DB.Model(&model.UIAgentTask{})

	if keyword != "" {
		db = db.Where("user_prompt LIKE ?", "%"+keyword+"%")
	}
	if deviceID != "" {
		db = db.Where("device_id = ?", deviceID)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to count tasks: %v", err)})
		return
	}

	var tasks []model.UIAgentTask
	if err := db.Order("created_at DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&tasks).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to list tasks: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"tasks":     tasks,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetTask returns a specific task with its steps
func (s *UIAgentService) GetTask(c *gin.Context) {
	taskID := c.Param("id")
	if taskID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "task id is required"})
		return
	}

	var task model.UIAgentTask
	if err := global.DB.Where("task_id = ?", taskID).First(&task).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	// Get steps
	var steps []model.UIAgentStep
	if err := global.DB.Where("task_id = ?", taskID).Order("step_index ASC").Find(&steps).Error; err != nil {
		zap.L().Warn("failed to load steps", zap.Error(err))
		steps = []model.UIAgentStep{}
	}

	// Parse plan steps
	var planSteps []string
	if task.PlanSteps != "" {
		if err := json.Unmarshal([]byte(task.PlanSteps), &planSteps); err != nil {
			zap.L().Warn("failed to parse plan steps", zap.Error(err))
		}
	}

	// Load LLM interactions for this task
	var interactions []model.LLMInteraction
	if err := global.DB.
		Where("task_id = ?", taskID).
		Order("created_at ASC").
		Find(&interactions).Error; err != nil {
		zap.L().Warn("failed to load LLM interactions", zap.Error(err))
		interactions = []model.LLMInteraction{}
	}

	c.JSON(http.StatusOK, gin.H{
		"task":         task,
		"steps":        steps,
		"plan_steps":   planSteps,
		"interactions": interactions,
	})
}

// mustMarshalJSON marshals data to JSON bytes, panicking on error
func mustMarshalJSON(data interface{}) []byte {
	bytes, err := json.Marshal(data)
	if err != nil {
		panic(fmt.Sprintf("failed to marshal JSON: %v", err))
	}
	return bytes
}

// StopTask stops a running task
func (s *UIAgentService) StopTask(c *gin.Context) {
	taskID := c.Param("id")
	if taskID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "task id is required"})
		return
	}

	// Check if task is running
	runningTasks.mu.RLock()
	cancel, isRunning := runningTasks.tasks[taskID]
	runningTasks.mu.RUnlock()

	if !isRunning {
		c.JSON(http.StatusBadRequest, gin.H{"error": "task is not running"})
		return
	}

	// Cancel the context
	cancel()

	// Unregister task
	runningTasks.mu.Lock()
	delete(runningTasks.tasks, taskID)
	runningTasks.mu.Unlock()

	// Update task status in database
	now := time.Now()
	if err := global.DB.Model(&model.UIAgentTask{}).
		Where("task_id = ?", taskID).
		Updates(map[string]interface{}{
			"status":       "stopped",
			"completed_at": &now,
		}).Error; err != nil {
		zap.L().Warn("failed to update task status", zap.Error(err))
	}

	// Broadcast stop event
	websocket.BroadcastEvent(taskID, &model.TaskEvent{
		Type:      model.EventTypeTaskEnd,
		Timestamp: time.Now(),
		TaskID:    taskID,
		Payload: map[string]interface{}{
			"success": false,
			"error":   "task stopped by user",
		},
	})

	c.JSON(http.StatusOK, gin.H{
		"message": "task stopped",
		"task_id": taskID,
	})
}
