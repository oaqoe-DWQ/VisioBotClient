package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/lingcetech/visiobotclient/executor/config"
	"github.com/lingcetech/visiobotclient/executor/global"
	"github.com/lingcetech/visiobotclient/executor/llm/tools"
	"github.com/lingcetech/visiobotclient/executor/model"
	"github.com/lingcetech/visiobotclient/executor/uiagent"
	"github.com/lingcetech/visiobotclient/executor/uiagent/adb"
	"github.com/lingcetech/visiobotclient/executor/utils"
	"github.com/lingcetech/visiobotclient/executor/websocket"
	"github.com/tmc/langchaingo/callbacks"
	"github.com/tmc/langchaingo/llms"
	langtools "github.com/tmc/langchaingo/tools"
	"go.uber.org/zap"
)

// PlanTaskResult contains the result of task planning
type PlanTaskResult struct {
	Steps       []string              `json:"steps"` // Planned task steps
	Interaction *LLMInteractionRecord `json:"-"`     // LLM interaction record for database storage
}

// PlanStepActionsResult contains the result of step action planning
type PlanStepActionsResult struct {
	Actions     []string              `json:"actions"` // Planned actions for the step
	Interaction *LLMInteractionRecord `json:"-"`       // LLM interaction record for database storage
}

// LLMInteractionRecord records LLM interaction for database storage
type LLMInteractionRecord struct {
	TaskID       string                 `json:"task_id"`
	StepIndex    int                    `json:"step_index"` // -1 for PlanTask, >=0 for step actions
	RequestData  map[string]interface{} `json:"request_data"`
	ResponseData map[string]interface{} `json:"response_data"`
	LatencyMs    int64                  `json:"latency_ms"`
	Success      bool                   `json:"success"`
	Error        string                 `json:"error,omitempty"`
}

// AgentConfig holds configuration for the LangChain Agent.
type AgentConfig struct {
	// LLM settings
	BaseURL         string
	APIKey          string
	Model           string
	ReasoningEffort string // Reasoning effort level

	// Agent settings
	DeviceID        string
	Lang            string // "zh" or "en"
	MaxSteps        int
	Stream          bool
	SystemPrompt    string // Custom system prompt (optional)
	UseTaskPlanning bool   // Whether to use task decomposition planning

	// Callbacks for streaming
	OnToken func(token string)
}

// StepResult represents the result of a single agent step.
type StepResult struct {
	Success  bool
	Finished bool
	Thinking string
	Message  string
	Action   *ParsedAction
	Log      *RunLog
	Err      error
}

// ParsedAction represents a parsed action from the agent.
type ParsedAction struct {
	Name string
	Args map[string]interface{}
	Raw  string
}

// RunLog records the execution history.
type RunLog struct {
	Task      string
	DeviceID  string
	Steps     []StepExecution
	Variables map[string]interface{}
}

// StepExecution records a single step execution.
type StepExecution struct {
	Index     int
	Action    string
	Result    uiagent.StepExecResult
	Timestamp time.Time
}

// OperationRecord records a single operation in history.
type OperationRecord struct {
	StepIndex int
	Thinking  string
	Action    string
	Result    string
	Timestamp time.Time
}

// UIAgent defines the interface for UI automation agent.
type UIAgent interface {
	Run(ctx context.Context, task string) (*StepResult, error)
	Step(ctx context.Context, task string) (*StepResult, error)
	PlanTask(ctx context.Context, task string) (*PlanTaskResult, error)
	PlanStepActions(ctx context.Context, step string) (*PlanStepActionsResult, error)
	Reset()
	GetLog() *RunLog
	SetTaskID(taskID string)
	GetPlanSteps() []string
	SetPlanSteps(steps []string)
}

// LangChainAgent implements UIAgent using langchaingo.
type LangChainAgent struct {
	config   AgentConfig
	llm      llms.Model
	memory   *ConversationMemory
	tools    []langtools.Tool
	runner   tools.UIRunner
	platform tools.Platform

	log              RunLog
	operationHistory []OperationRecord
	taskID           string   // Current task ID for interaction records
	planSteps        []string // Planned task steps
}

// NewLangChainAgent creates a new LangChain-based agent.
func NewLangChainAgent(cfg AgentConfig, runner tools.UIRunner, platform tools.Platform) (*LangChainAgent, error) {
	// Create LLM client
	client, err := NewClient(Config{
		BaseURL: cfg.BaseURL,
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
	})
	if err != nil {
		return nil, fmt.Errorf("create LLM client: %w", err)
	}
	llm := client.GetLLM()

	// Create memory
	memory := NewConversationMemory(DefaultMemoryConfig())

	// Create tools
	agentTools := make([]langtools.Tool, 0)

	// Add UI tools
	uiTools := tools.CreateUITools(cfg.DeviceID, runner)
	agentTools = append(agentTools, uiTools...)

	// Add screenshot tool
	screenshotTool := tools.CreateScreenshotTool(cfg.DeviceID, platform)
	agentTools = append(agentTools, screenshotTool)

	// Add interaction tools (Take_over, Note, Interact)
	interactionTools := tools.CreateInteractionTools("", 0) // TaskID and StepIndex will be set at runtime
	agentTools = append(agentTools, interactionTools...)

	// Add extension tools (with LLM for translation/doc generation)
	extTools := tools.CreateExtensionTools(llm)
	agentTools = append(agentTools, extTools...)

	agent := &LangChainAgent{
		config:   cfg,
		llm:      llm,
		memory:   memory,
		tools:    agentTools,
		runner:   runner,
		platform: platform,
		log: RunLog{
			Task:      "",
			DeviceID:  cfg.DeviceID,
			Steps:     []StepExecution{},
			Variables: make(map[string]interface{}),
		},
	}

	return agent, nil
}

// PlanTask breaks down a task into steps using LLM
func (a *LangChainAgent) PlanTask(ctx context.Context, task string) (*PlanTaskResult, error) {
	zap.L().Info("LangChainAgent.PlanTask started", zap.String("task", task))

	startTime := time.Now()
	defer func() {
		duration := time.Since(startTime)
		zap.L().Info("LangChainAgent.PlanTask completed", zap.Duration("duration", duration))
	}()

	// Build prompt for task decomposition
	prompt := a.buildTaskPlanningPrompt(task)

	// Prepare messages
	systemPrompt := a.getTaskPlanningSystemPrompt()
	messages := []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeSystem, systemPrompt),
		llms.TextParts(llms.ChatMessageTypeHuman, prompt),
	}

	// Call LLM
	llmResult, err := a.llm.GenerateContent(ctx, messages, llms.WithTemperature(0.1))
	if err != nil {
		zap.L().Error("PlanTask LLM call failed", zap.Error(err))
		return nil, fmt.Errorf("llm call failed: %w", err)
	}

	// Extract response
	response := ""
	if len(llmResult.Choices) > 0 {
		response = llmResult.Choices[0].Content
	}

	// Parse steps from response
	steps, err := a.parseTaskPlanningResponse(response)
	if err != nil {
		zap.L().Warn("Failed to parse task planning response, falling back to single step", zap.String("response", response), zap.Error(err))
		steps = []string{task} // Fallback to original task as single step
	}

	// Create interaction record
	interaction := &LLMInteractionRecord{
		TaskID:    a.taskID,
		StepIndex: -1, // -1 indicates PlanTask
		RequestData: map[string]interface{}{
			"task":   task,
			"prompt": prompt,
			"system": systemPrompt,
		},
		ResponseData: map[string]interface{}{
			"raw_response": response,
			"parsed_steps": steps,
		},
		LatencyMs: time.Since(startTime).Milliseconds(),
		Success:   err == nil,
		Error:     "",
	}
	if err != nil {
		interaction.Error = err.Error()
	}

	zap.L().Info("PlanTask completed successfully",
		zap.Int("step_count", len(steps)),
		zap.Strings("steps", steps))

	return &PlanTaskResult{
		Steps:       steps,
		Interaction: interaction,
	}, nil
}

// PlanStepActions converts a single step into executable UI actions
func (a *LangChainAgent) PlanStepActions(ctx context.Context, step string) (*PlanStepActionsResult, error) {
	zap.L().Info("LangChainAgent.PlanStepActions started", zap.String("step", step))

	startTime := time.Now()
	defer func() {
		duration := time.Since(startTime)
		zap.L().Info("LangChainAgent.PlanStepActions completed", zap.Duration("duration", duration))
	}()

	// Get current screen state
	state, err := a.platform.CaptureState(ctx)
	if err != nil {
		zap.L().Error("Failed to capture screen state", zap.Error(err))
		return nil, fmt.Errorf("capture state: %w", err)
	}

	// Build prompt for step action planning
	prompt := a.buildStepActionPlanningPrompt(step, state)

	// Prepare messages
	systemPrompt := a.getStepActionPlanningSystemPrompt()
	messages := []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeSystem, systemPrompt),
		llms.TextParts(llms.ChatMessageTypeHuman, prompt),
	}

	// Call LLM
	llmResult, err := a.llm.GenerateContent(ctx, messages, llms.WithTemperature(0.1))
	if err != nil {
		zap.L().Error("PlanStepActions LLM call failed", zap.Error(err))
		return nil, fmt.Errorf("llm call failed: %w", err)
	}

	// Extract response
	response := ""
	if len(llmResult.Choices) > 0 {
		response = llmResult.Choices[0].Content
	}

	// Parse actions from response
	actions, err := a.parseStepActionPlanningResponse(response)
	if err != nil {
		zap.L().Warn("Failed to parse step action planning response", zap.String("response", response), zap.Error(err))
		actions = []string{step} // Fallback to original step as single action
	}

	// Create interaction record (step index will be set by caller)
	interaction := &LLMInteractionRecord{
		TaskID:    a.taskID,
		StepIndex: 0, // Will be updated by caller
		RequestData: map[string]interface{}{
			"step": step,
			"screen": map[string]interface{}{
				"app":             state.App,
				"screenshot_size": len(state.ScreenshotBase64),
				"page_source_size": func() int {
					if ps, ok := state.Extras["page_source"].(string); ok {
						return len(ps)
					} else {
						return 0
					}
				}(),
			},
			"prompt": prompt,
			"system": systemPrompt,
		},
		ResponseData: map[string]interface{}{
			"raw_response":   response,
			"parsed_actions": actions,
		},
		LatencyMs: time.Since(startTime).Milliseconds(),
		Success:   err == nil,
		Error:     "",
	}
	if err != nil {
		interaction.Error = err.Error()
	}

	zap.L().Info("PlanStepActions completed successfully",
		zap.Int("action_count", len(actions)),
		zap.Strings("actions", actions))

	return &PlanStepActionsResult{
		Actions:     actions,
		Interaction: interaction,
	}, nil
}

// Run executes the full task until completion or max steps using task decomposition.
func (a *LangChainAgent) Run(ctx context.Context, task string) (*StepResult, error) {
	zap.L().Info("LangChainAgent.Run started", zap.String("task", task), zap.String("device_id", a.config.DeviceID))
	a.log.Task = task

	// Step 1: Plan the task into steps
	zap.L().Info("planning task into steps")
	planResult, err := a.PlanTask(ctx, task)
	if err != nil {
		zap.L().Error("task planning failed", zap.Error(err))
		// Fallback: treat original task as single step
		a.planSteps = []string{task}
		zap.L().Info("fallback to single step", zap.Strings("plan_steps", a.planSteps))
	} else {
		a.planSteps = planResult.Steps
		zap.L().Info("task planned successfully", zap.Int("step_count", len(a.planSteps)), zap.Strings("steps", a.planSteps))

		// Store plan steps in log variables for export/replay
		if a.log.Variables == nil {
			a.log.Variables = make(map[string]interface{})
		}
		a.log.Variables["plan_steps"] = a.planSteps
	}

	// Broadcast task_plan_ready event immediately after planning
	if a.taskID != "" && len(a.planSteps) > 0 {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      "task_plan_ready",
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"plan_steps": a.planSteps,
			},
		})
		zap.L().Info("broadcasted task_plan_ready event", zap.Int("step_count", len(a.planSteps)))
	}

	// Step 2: Execute each planned step
	maxSteps := a.config.MaxSteps
	if maxSteps <= 0 {
		maxSteps = 30
	}

	var lastResult *StepResult
	stepIndex := 0

	for stepIndex < len(a.planSteps) && stepIndex < maxSteps {
		currentStep := a.planSteps[stepIndex]
		zap.L().Info("executing planned step",
			zap.Int("step_index", stepIndex+1),
			zap.Int("total_steps", len(a.planSteps)),
			zap.String("step", currentStep))

		// Execute the step
		result, err := a.StepWithPlan(ctx, currentStep, stepIndex)
		if result != nil {
			lastResult = result
		}
		if err != nil {
			zap.L().Error("step execution failed", zap.Int("step_index", stepIndex), zap.Error(err))
			return result, err
		}

		// Check if step is completed (Finish action called)
		if result != nil && result.Finished {
			zap.L().Info("step completed", zap.Int("step_index", stepIndex))
			stepIndex++
			continue
		}

		// Check if we should skip this step
		if result != nil && result.Action != nil && strings.ToLower(result.Action.Name) == "skip" {
			zap.L().Info("step skipped", zap.Int("step_index", stepIndex))
			stepIndex++
			continue
		}

		// If step didn't finish and wasn't skipped, continue to next iteration
		// This allows for multi-action steps that need several LLM calls
	}

	// Check if all planned steps are completed
	if stepIndex >= len(a.planSteps) {
		if lastResult == nil {
			return nil, errors.New("all steps completed but no result")
		}
		zap.L().Info("all planned steps completed successfully")
		return lastResult, nil
	}

	// Max steps reached before completing all planned steps
	if lastResult == nil {
		return nil, errors.New("no steps executed")
	}
	lastResult.Err = fmt.Errorf("max steps reached: %d (completed %d/%d planned steps)", maxSteps, stepIndex, len(a.planSteps))
	return lastResult, lastResult.Err
}

// Step executes a single agent step by directly calling the LLM.
func (a *LangChainAgent) Step(ctx context.Context, task string) (*StepResult, error) {
	zap.L().Info("LangChainAgent.Step started", zap.String("task", task))
	startTime := time.Now()
	stepIndex := len(a.log.Steps)

	// Broadcast step_start event
	if a.taskID != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeStepStart,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index":   stepIndex,
				"step_content": task,
			},
		})
	}

	// Capture current screen state
	zap.L().Info("capturing screen state")
	state, err := a.platform.CaptureState(ctx)
	if err != nil {
		zap.L().Error("failed to capture screen state", zap.Error(err))
		return &StepResult{
			Success:  false,
			Finished: false,
			Err:      fmt.Errorf("capture state: %w", err),
		}, err
	}
	zap.L().Info("screen state captured", zap.String("app", state.App))

	// Broadcast screenshot event
	if a.taskID != "" && state.ScreenshotBase64 != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeScreenshot,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index": stepIndex,
				"base64":     state.ScreenshotBase64,
			},
		})
	}

	// Build input with context
	input := a.buildInput(task, state)
	zap.L().Debug("built input for LLM", zap.Int("input_length", len(input)))

	// Get system prompt
	systemPrompt := a.getSystemPrompt()

	// Upload screenshot to Qiniu and get URL for LLM vision
	var screenshotURL string
	if state.ScreenshotBase64 != "" {
		screenshotData, decodeErr := base64.StdEncoding.DecodeString(state.ScreenshotBase64)
		if decodeErr != nil {
			zap.L().Warn("failed to decode screenshot base64", zap.Error(decodeErr))
		} else {
			// Get Qiniu config from database
			qiniuCfg := a.getQiniuConfigFromDB()
			if qiniuCfg != nil {
				_, url, uploadErr := utils.UploadScreenshotWithQiniuConfig(ctx, qiniuCfg, screenshotData, a.config.DeviceID, a.taskID, len(a.log.Steps))
				if uploadErr != nil {
					zap.L().Warn("failed to upload screenshot to Qiniu", zap.Error(uploadErr))
				} else {
					screenshotURL = url
					zap.L().Info("screenshot uploaded to Qiniu", zap.String("url", screenshotURL))
				}
			} else {
				zap.L().Warn("Qiniu config not available from database, skipping screenshot upload")
			}
		}
	}

	// Call LLM directly
	zap.L().Info("calling LLM directly")

	// Build messages with optional screenshot
	var messages []llms.MessageContent
	messages = append(messages, llms.TextParts(llms.ChatMessageTypeSystem, systemPrompt))

	useURL := screenshotURL != ""
	if useURL {
		// Include screenshot as image part along with text
		messages = append(messages, llms.MessageContent{
			Role: llms.ChatMessageTypeHuman,
			Parts: []llms.ContentPart{
				llms.TextPart(input),
				llms.ImageURLPart(screenshotURL),
			},
		})
	} else {
		messages = append(messages, llms.TextParts(llms.ChatMessageTypeHuman, input))
	}

	llmResult, err := a.llm.GenerateContent(ctx, messages, llms.WithTemperature(0.1))

	// Retry with base64 if LLM call fails with image access error
	if err != nil && useURL && (strings.Contains(err.Error(), "no such host") || strings.Contains(err.Error(), "dial tcp") || strings.Contains(err.Error(), "download") || strings.Contains(err.Error(), "image")) {
		zap.L().Warn("LLM call failed with image URL error, retrying with base64", zap.Error(err))

		// Rebuild messages with base64 image instead of URL
		var retryMessages []llms.MessageContent
		retryMessages = append(retryMessages, llms.TextParts(llms.ChatMessageTypeSystem, systemPrompt))

		if state.ScreenshotBase64 != "" {
			// Use base64 encoded image directly
			base64ImageURL := "data:image/png;base64," + state.ScreenshotBase64
			retryMessages = append(retryMessages, llms.MessageContent{
				Role: llms.ChatMessageTypeHuman,
				Parts: []llms.ContentPart{
					llms.TextPart(input),
					llms.ImageURLPart(base64ImageURL),
				},
			})
		} else {
			retryMessages = append(retryMessages, llms.TextParts(llms.ChatMessageTypeHuman, input))
		}

		// Retry LLM call
		llmResult, err = a.llm.GenerateContent(ctx, retryMessages, llms.WithTemperature(0.1))
	}

	if err != nil {
		zap.L().Error("LLM call error", zap.Error(err))
		return &StepResult{
			Success:  false,
			Finished: false,
			Message:  err.Error(),
			Err:      err,
		}, err
	}

	// Extract response
	output := ""
	if len(llmResult.Choices) > 0 {
		output = llmResult.Choices[0].Content
	}
	zap.L().Info("LLM returned", zap.String("output", output))

	// Parse thinking and answer from response
	thinking, answer := a.parseThinkAnswer(output)
	zap.L().Debug("parsed response", zap.String("thinking", truncateStr(thinking, 200)), zap.String("answer", answer))

	// Broadcast thinking event
	if a.taskID != "" && thinking != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeThinking,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index": stepIndex,
				"full_text":  thinking,
				"thinking":   thinking,
				"done":       true,
			},
		})
	}

	// Parse action from answer
	action := a.parseActionFromAnswer(answer)
	zap.L().Info("parsed action", zap.String("action_name", action.Name), zap.Any("action_args", action.Args))

	// Broadcast action event
	if a.taskID != "" && action.Name != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeAction,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index": stepIndex,
				"action":     action.Name,
				"params":     action.Args,
			},
		})
	}

	// Execute the action if parsed
	var execSuccess bool = true
	var execError string
	var execOutput map[string]interface{}
	lowerAction := strings.ToLower(action.Name)
	if lowerAction != "" && lowerAction != "finish" && lowerAction != "skip" {
		execSuccess, execError, execOutput = a.executeAction(ctx, action)
		if execSuccess {
			execError = ""
		}
		zap.L().Info("action executed", zap.Bool("success", execSuccess), zap.Any("output", execOutput))
	}

	// Save to memory
	_ = a.memory.SaveContext(ctx, input, output)

	// Check if finished
	finished := lowerAction == "finish" || lowerAction == "done" || strings.Contains(output, "finish(")

	zap.L().Info("step execution result", zap.Bool("finished", finished), zap.String("action_name", action.Name))

	// Record step
	stepExec := StepExecution{
		Index:     stepIndex,
		Action:    action.Raw,
		Timestamp: startTime,
		Result: uiagent.StepExecResult{
			Success:   execSuccess,
			Error:     execError,
			StartedAt: startTime,
			EndedAt:   time.Now(),
			Output:    execOutput,
		},
	}
	a.log.Steps = append(a.log.Steps, stepExec)

	// Record operation history
	a.operationHistory = append(a.operationHistory, OperationRecord{
		StepIndex: stepIndex,
		Thinking:  thinking,
		Action:    action.Raw,
		Result:    output,
		Timestamp: time.Now(),
	})

	// Save step to database
	endTime := time.Now()
	durationMs := endTime.Sub(startTime).Milliseconds()
	if a.taskID != "" && global.DB != nil {
		actionParamsJSON, _ := json.Marshal(action.Args)
		dbStep := &model.UIAgentStep{
			TaskID:           a.taskID,
			StepIndex:        stepIndex,
			ActionName:       action.Name,
			ActionParams:     string(actionParamsJSON),
			Thinking:         thinking,
			Message:          buildDoMessage(action.Name, action.Args),
			CurrentApp:       state.App,
			ScreenshotBase64: state.ScreenshotBase64,
			ScreenshotURL:    screenshotURL,
			AdbCommand:       "",
			AdbOutput:        "",
			Success:          execSuccess,
			Error:            execError,
			StartedAt:        startTime,
			EndedAt:          &endTime,
			DurationMs:       durationMs,
		}
		if execOutput != nil {
			if cmd, ok := execOutput["adb_command"].(string); ok {
				dbStep.AdbCommand = cmd
			}
			if out, ok := execOutput["adb_output"].(string); ok {
				dbStep.AdbOutput = out
			}
		}
		// Get page source if available
		if state.PageSource != "" {
			dbStep.PageSource = state.PageSource
		}
		if err := global.DB.Create(dbStep).Error; err != nil {
			zap.L().Warn("failed to save step to database", zap.Error(err))
		} else {
			zap.L().Info("step saved to database", zap.Int("step_index", stepIndex), zap.Uint("step_id", dbStep.ID))
		}
	}

	// Update task current_step in database
	if a.taskID != "" && global.DB != nil {
		if err := global.DB.Model(&model.UIAgentTask{}).
			Where("task_id = ?", a.taskID).
			Update("current_step", stepIndex+1).Error; err != nil {
			zap.L().Warn("failed to update task current_step", zap.Error(err))
		}
	}

	// Broadcast step_end event
	if a.taskID != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeStepEnd,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index":  stepIndex,
				"success":     execSuccess,
				"duration_ms": durationMs,
				"error":       execError,
			},
		})
	}

	return &StepResult{
		Success:  execSuccess,
		Finished: finished,
		Thinking: thinking,
		Message:  output,
		Action:   action,
	}, nil
}

// StepWithPlan executes a single planned step with enhanced context by directly calling the LLM.
func (a *LangChainAgent) StepWithPlan(ctx context.Context, step string, stepIndex int) (*StepResult, error) {
	zap.L().Info("LangChainAgent.StepWithPlan started", zap.String("step", step), zap.Int("step_index", stepIndex))
	startTime := time.Now()

	// Broadcast step_start event
	if a.taskID != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeStepStart,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index":   stepIndex,
				"step_content": step,
			},
		})
	}

	// Capture current screen state
	zap.L().Info("capturing screen state")
	state, err := a.platform.CaptureState(ctx)
	if err != nil {
		zap.L().Error("failed to capture screen state", zap.Error(err))
		return &StepResult{
			Success:  false,
			Finished: false,
			Err:      fmt.Errorf("capture state: %w", err),
		}, err
	}
	zap.L().Info("screen state captured", zap.String("app", state.App))

	// Broadcast screenshot event
	if a.taskID != "" && state.ScreenshotBase64 != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeScreenshot,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index": stepIndex,
				"base64":     state.ScreenshotBase64,
			},
		})
	}

	// Build input with enhanced context including plan information
	input := a.buildStepInputWithPlan(step, stepIndex, state)
	zap.L().Debug("built input for LLM", zap.Int("input_length", len(input)))

	// Get system prompt
	systemPrompt := a.getSystemPrompt()

	// Upload screenshot to Qiniu and get URL for LLM vision
	var screenshotURL string
	if state.ScreenshotBase64 != "" {
		screenshotData, decodeErr := base64.StdEncoding.DecodeString(state.ScreenshotBase64)
		if decodeErr != nil {
			zap.L().Warn("failed to decode screenshot base64", zap.Error(decodeErr))
		} else {
			// Get Qiniu config from database
			qiniuCfg := a.getQiniuConfigFromDB()
			if qiniuCfg != nil {
				_, url, uploadErr := utils.UploadScreenshotWithQiniuConfig(ctx, qiniuCfg, screenshotData, a.config.DeviceID, a.taskID, stepIndex)
				if uploadErr != nil {
					zap.L().Warn("failed to upload screenshot to Qiniu", zap.Error(uploadErr))
				} else {
					screenshotURL = url
					zap.L().Info("screenshot uploaded to Qiniu", zap.String("url", screenshotURL))
				}
			} else {
				zap.L().Warn("Qiniu config not available from database, skipping screenshot upload")
			}
		}
	}

	// Call LLM directly
	zap.L().Info("calling LLM directly")

	// Build messages with optional screenshot
	var messages []llms.MessageContent
	messages = append(messages, llms.TextParts(llms.ChatMessageTypeSystem, systemPrompt))

	useURL := screenshotURL != ""
	if useURL {
		// Include screenshot as image part along with text
		messages = append(messages, llms.MessageContent{
			Role: llms.ChatMessageTypeHuman,
			Parts: []llms.ContentPart{
				llms.TextPart(input),
				llms.ImageURLPart(screenshotURL),
			},
		})
	} else {
		messages = append(messages, llms.TextParts(llms.ChatMessageTypeHuman, input))
	}

	llmResult, err := a.llm.GenerateContent(ctx, messages, llms.WithTemperature(0.1))

	// Retry with base64 if LLM call fails with image access error
	if err != nil && useURL && (strings.Contains(err.Error(), "no such host") || strings.Contains(err.Error(), "dial tcp") || strings.Contains(err.Error(), "download") || strings.Contains(err.Error(), "image")) {
		zap.L().Warn("LLM call failed with image URL error, retrying with base64", zap.Error(err))

		// Rebuild messages with base64 image instead of URL
		var retryMessages []llms.MessageContent
		retryMessages = append(retryMessages, llms.TextParts(llms.ChatMessageTypeSystem, systemPrompt))

		if state.ScreenshotBase64 != "" {
			// Use base64 encoded image directly
			base64ImageURL := "data:image/png;base64," + state.ScreenshotBase64
			retryMessages = append(retryMessages, llms.MessageContent{
				Role: llms.ChatMessageTypeHuman,
				Parts: []llms.ContentPart{
					llms.TextPart(input),
					llms.ImageURLPart(base64ImageURL),
				},
			})
		} else {
			retryMessages = append(retryMessages, llms.TextParts(llms.ChatMessageTypeHuman, input))
		}

		// Retry LLM call
		llmResult, err = a.llm.GenerateContent(ctx, retryMessages, llms.WithTemperature(0.1))
	}

	if err != nil {
		zap.L().Error("LLM call error", zap.Error(err))
		return &StepResult{
			Success:  false,
			Finished: false,
			Message:  err.Error(),
			Err:      err,
		}, err
	}

	// Extract response
	output := ""
	if len(llmResult.Choices) > 0 {
		output = llmResult.Choices[0].Content
	}
	zap.L().Info("LLM returned", zap.String("output", output))

	// Parse thinking and answer from response
	thinking, answer := a.parseThinkAnswer(output)
	zap.L().Debug("parsed response", zap.String("thinking", truncateStr(thinking, 200)), zap.String("answer", answer))

	// Broadcast thinking event
	if a.taskID != "" && thinking != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeThinking,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index": stepIndex,
				"full_text":  thinking,
				"thinking":   thinking,
				"done":       true,
			},
		})
	}

	// Parse action from answer
	action := a.parseActionFromAnswer(answer)
	zap.L().Info("parsed action", zap.String("action_name", action.Name), zap.Any("action_args", action.Args))

	// Broadcast action event
	if a.taskID != "" && action.Name != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeAction,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index": stepIndex,
				"action":     action.Name,
				"params":     action.Args,
			},
		})
	}

	// Execute the action if parsed
	var execSuccess bool = true
	var execError string
	var execOutput map[string]interface{}
	lowerAction := strings.ToLower(action.Name)
	if lowerAction != "" && lowerAction != "finish" && lowerAction != "skip" {
		execSuccess, execError, execOutput = a.executeAction(ctx, action)
		if execSuccess {
			execError = ""
		}
		zap.L().Info("action executed", zap.Bool("success", execSuccess), zap.Any("output", execOutput))
	}

	// Save to memory
	_ = a.memory.SaveContext(ctx, input, output)

	// Check if finished
	finished := lowerAction == "finish" || lowerAction == "done" || strings.Contains(output, "finish(")

	zap.L().Info("step execution result", zap.Bool("finished", finished), zap.String("action_name", action.Name))

	// Record step
	stepExec := StepExecution{
		Index:     len(a.log.Steps),
		Action:    action.Raw,
		Timestamp: startTime,
		Result: uiagent.StepExecResult{
			Success:   execSuccess,
			Error:     execError,
			StartedAt: startTime,
			EndedAt:   time.Now(),
			Output:    execOutput,
		},
	}
	a.log.Steps = append(a.log.Steps, stepExec)

	// Record operation history
	a.operationHistory = append(a.operationHistory, OperationRecord{
		StepIndex: len(a.log.Steps) - 1,
		Thinking:  thinking,
		Action:    action.Raw,
		Result:    output,
		Timestamp: time.Now(),
	})

	// Save step to database
	endTime := time.Now()
	durationMs := endTime.Sub(startTime).Milliseconds()
	if a.taskID != "" && global.DB != nil {
		actionParamsJSON, _ := json.Marshal(action.Args)
		dbStep := &model.UIAgentStep{
			TaskID:           a.taskID,
			StepIndex:        stepIndex,
			ActionName:       action.Name,
			ActionParams:     string(actionParamsJSON),
			Thinking:         thinking,
			Message:          buildDoMessage(action.Name, action.Args),
			CurrentApp:       state.App,
			ScreenshotBase64: state.ScreenshotBase64,
			ScreenshotURL:    screenshotURL,
			Success:          execSuccess,
			Error:            execError,
			StartedAt:        startTime,
			EndedAt:          &endTime,
			DurationMs:       durationMs,
		}
		// Get page source if available
		if pageSource, ok := state.Extras["page_source"].(string); ok {
			dbStep.PageSource = pageSource
		}
		if execOutput != nil {
			if cmd, ok := execOutput["adb_command"].(string); ok {
				dbStep.AdbCommand = cmd
			}
			if out, ok := execOutput["adb_output"].(string); ok {
				dbStep.AdbOutput = out
			}
		}
		if err := global.DB.Create(dbStep).Error; err != nil {
			zap.L().Warn("failed to save step to database", zap.Error(err))
		} else {
			zap.L().Info("step saved to database", zap.Int("step_index", stepIndex), zap.Uint("step_id", dbStep.ID))
		}
	}

	// Update task current_step in database
	if a.taskID != "" && global.DB != nil {
		if err := global.DB.Model(&model.UIAgentTask{}).
			Where("task_id = ?", a.taskID).
			Update("current_step", stepIndex+1).Error; err != nil {
			zap.L().Warn("failed to update task current_step", zap.Error(err))
		}
	}

	// Broadcast step_end event
	if a.taskID != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeStepEnd,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index":  stepIndex,
				"success":     execSuccess,
				"duration_ms": durationMs,
				"error":       execError,
			},
		})
	}

	return &StepResult{
		Success:  execSuccess,
		Finished: finished,
		Thinking: thinking,
		Message:  output,
		Action:   action,
	}, nil
}

// Reset clears the agent state.
func (a *LangChainAgent) Reset() {
	_ = a.memory.Clear(context.Background())
	a.operationHistory = nil
	a.log = RunLog{
		Task:      "",
		DeviceID:  a.config.DeviceID,
		Steps:     []StepExecution{},
		Variables: make(map[string]interface{}),
	}
	a.planSteps = nil
	a.taskID = ""
}

// GetLog returns the execution log.
func (a *LangChainAgent) GetLog() *RunLog {
	return &a.log
}

// SetTaskID sets the current task ID for interaction records
func (a *LangChainAgent) SetTaskID(taskID string) {
	a.taskID = taskID
	// Also set the task context for interaction tools
	tools.GlobalInteractionManager.SetTaskContext(taskID, 0)
}

// GetPlanSteps returns the planned task steps
func (a *LangChainAgent) GetPlanSteps() []string {
	return a.planSteps
}

// SetPlanSteps sets the planned task steps
func (a *LangChainAgent) SetPlanSteps(steps []string) {
	a.planSteps = steps
}

// ExecuteCleanupSteps performs cleanup actions when task finishes:
// 1. Exit the current app (recorded as a step for replay)
// 2. Restore ADB keyboard to original IME
// This should be called by the service layer after the entire task completes.
func (a *LangChainAgent) ExecuteCleanupSteps(ctx context.Context) {
	zap.L().Info("executing cleanup steps for task completion")

	// Determine last step index from log
	lastStepIndex := len(a.log.Steps) - 1
	if lastStepIndex < 0 {
		lastStepIndex = 0
	}

	// Step 1: Exit the current app
	exitStepIndex := lastStepIndex + 1
	exitStartTime := time.Now()
	exitSuccess := true
	exitError := ""

	// Get current app package name (detect from device)
	currentApp := ""

	// Broadcast step_start for exit_app
	if a.taskID != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeStepStart,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index":   exitStepIndex,
				"step_content": "退出应用",
				"action_name":  "exit_app",
			},
		})
	}

	// Execute exit_app action using ADB
	if currentApp == "" {
		// Try to detect current app if not available from state
		detectedApp, detectErr := adb.GetCurrentApp(a.config.DeviceID)
		if detectErr == nil && detectedApp != "" {
			currentApp = detectedApp
		}
	}

	if currentApp != "" {
		_, _, err := adb.ForceStopApp(currentApp, a.config.DeviceID)
		if err != nil {
			exitSuccess = false
			exitError = err.Error()
			zap.L().Warn("exit_app action failed", zap.Error(err))
		} else {
			zap.L().Info("exit_app action succeeded", zap.String("package", currentApp))
		}
	} else {
		zap.L().Warn("exit_app skipped: no current app detected")
	}

	// Broadcast action event for exit_app
	if a.taskID != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeAction,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index": exitStepIndex,
				"action":     "exit_app",
				"params": map[string]interface{}{
					"package": currentApp,
				},
			},
		})
	}

	// Record exit_app step execution
	exitStepExec := StepExecution{
		Index:     len(a.log.Steps),
		Action:    fmt.Sprintf("exit_app(package=%s)", currentApp),
		Timestamp: exitStartTime,
		Result: uiagent.StepExecResult{
			Success:   exitSuccess,
			Error:     exitError,
			StartedAt: exitStartTime,
			EndedAt:   time.Now(),
		},
	}
	a.log.Steps = append(a.log.Steps, exitStepExec)

	// Save exit_app step to database
	exitEndTime := time.Now()
	exitDurationMs := exitEndTime.Sub(exitStartTime).Milliseconds()
	if a.taskID != "" && global.DB != nil {
		exitParams := map[string]interface{}{"package": currentApp}
		exitParamsJSON, _ := json.Marshal(exitParams)
		dbStep := &model.UIAgentStep{
			TaskID:       a.taskID,
			StepIndex:    exitStepIndex,
			ActionName:   "exit_app",
			ActionParams: string(exitParamsJSON),
			Thinking:     "任务完成，退出当前应用",
			Message:      buildDoMessage("exit_app", exitParams),
			CurrentApp:   currentApp,
			Success:      exitSuccess,
			Error:        exitError,
			StartedAt:    exitStartTime,
			EndedAt:      &exitEndTime,
			DurationMs:   exitDurationMs,
		}
		if err := global.DB.Create(dbStep).Error; err != nil {
			zap.L().Warn("failed to save exit_app step to database", zap.Error(err))
		} else {
			zap.L().Info("exit_app step saved to database", zap.Int("step_index", exitStepIndex), zap.Uint("step_id", dbStep.ID))
		}
	}

	// Broadcast step_end for exit_app
	if a.taskID != "" {
		websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
			Type:      model.EventTypeStepEnd,
			Timestamp: time.Now(),
			TaskID:    a.taskID,
			Payload: map[string]interface{}{
				"step_index":  exitStepIndex,
				"success":     exitSuccess,
				"duration_ms": exitDurationMs,
				"error":       exitError,
			},
		})
	}

	// Step 2: Restore ADB keyboard
	zap.L().Info("restoring ADB keyboard to original IME")
	if err := adb.GetIMEManager().RestoreDevice(a.config.DeviceID); err != nil {
		zap.L().Warn("failed to restore ADB keyboard", zap.Error(err))
	} else {
		zap.L().Info("ADB keyboard restored successfully")
	}

	// Update task current_step in database
	if a.taskID != "" && global.DB != nil {
		if err := global.DB.Model(&model.UIAgentTask{}).
			Where("task_id = ?", a.taskID).
			Update("current_step", exitStepIndex+1).Error; err != nil {
			zap.L().Warn("failed to update task current_step after cleanup", zap.Error(err))
		}
	}

	zap.L().Info("cleanup steps completed")
}

// Helper methods

func (a *LangChainAgent) buildTaskPlanningPrompt(task string) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("请将以下用户任务分解为具体的执行步骤：\n\n任务：%s\n\n", task))
	sb.WriteString("【重要提示】：如果任务中包含了大致流程说明，请**严格按照该流程**生成测试步骤！\n\n")
	sb.WriteString("请按照以下原则进行任务分解：\n")
	sb.WriteString("1. **原子性**：每个步骤应该是独立、可完成的最小单元\n")
	sb.WriteString("2. **可执行性**：每个步骤都应该是可以通过UI操作实际完成的\n")
	sb.WriteString("3. **逻辑顺序**：步骤之间要有明确的先后依赖关系，必须遵循任务中提供的流程顺序\n")
	sb.WriteString("4. **完整性**：所有步骤组合起来能够完成整个任务\n")
	sb.WriteString("5. **流程遵循**：严格按照任务中提供的大致流程生成步骤，不要偏离\n\n")
	sb.WriteString("请返回JSON格式的结果：\n")
	sb.WriteString("{\n")
	sb.WriteString("  \"steps\": [\n")
	sb.WriteString("    \"步骤1的具体描述\",\n")
	sb.WriteString("    \"步骤2的具体描述\",\n")
	sb.WriteString("    \"...\"\n")
	sb.WriteString("  ]\n")
	sb.WriteString("}\n\n")
	sb.WriteString("只需要返回JSON，不要包含其他内容。")

	return sb.String()
}

func (a *LangChainAgent) getTaskPlanningSystemPrompt() string {
	return `你是一个专业的任务分解专家，擅长将复杂的用户任务分解为具体的、可执行的步骤，**特别擅长严格遵循任务中提供的流程进行分解**。

你的任务是将用户提供的自然语言任务分解为一系列具体的执行步骤，**如果任务中包含了大致流程说明，请严格按照该流程生成步骤，不要偏离**。

每个步骤都应该是：
1. 原子性的：独立完成，不依赖其他步骤
2. 可执行的：可以通过UI操作实际完成
3. 有序的：步骤之间有正确的执行顺序，必须严格遵循任务中提供的流程顺序
4. 完整的：所有步骤组合起来能够覆盖任务的所有方面

**关键要求**：
- 仔细阅读任务内容，识别其中是否包含流程说明
- 如果包含流程说明，**必须严格按照该流程的顺序生成步骤**
- 确保每个步骤都对应流程中的一个环节
- 不要添加流程中没有提到的步骤，也不要跳过流程中提到的步骤
- 保持步骤的具体性和可执行性`
}

func (a *LangChainAgent) parseTaskPlanningResponse(response string) ([]string, error) {
	// Try to find JSON in the response
	jsonStart := strings.Index(response, "{")
	jsonEnd := strings.LastIndex(response, "}")
	if jsonStart == -1 || jsonEnd == -1 || jsonEnd <= jsonStart {
		return nil, fmt.Errorf("no JSON found in response")
	}

	jsonStr := response[jsonStart : jsonEnd+1]

	var result struct {
		Steps []string `json:"steps"`
	}

	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	if len(result.Steps) == 0 {
		return nil, fmt.Errorf("no steps found in response")
	}

	return result.Steps, nil
}

func (a *LangChainAgent) buildStepActionPlanningPrompt(step string, state *tools.ScreenState) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("请将以下步骤转换为具体的UI操作序列：\n\n步骤：%s\n\n", step))

	// Add current app info
	if state.App != "" {
		sb.WriteString(fmt.Sprintf("当前应用：%s\n", state.App))
	}

	// Add page source info (truncated)
	if pageSource, ok := state.Extras["page_source"].(string); ok && pageSource != "" {
		if len(pageSource) > 1000 {
			pageSource = pageSource[:1000] + "..."
		}
		sb.WriteString(fmt.Sprintf("页面结构：\n%s\n\n", pageSource))
	}

	sb.WriteString("请分析这个步骤需要执行哪些UI操作，按照正确的顺序排列。\n")
	sb.WriteString("每个操作应该是可直接执行的UI动作，如：\n")
	sb.WriteString("- 点击某个按钮或元素\n")
	sb.WriteString("- 输入文本内容\n")
	sb.WriteString("- 滑动屏幕\n")
	sb.WriteString("- 等待加载\n")
	sb.WriteString("- 启动应用\n\n")
	sb.WriteString("请返回JSON格式的结果：\n")
	sb.WriteString("{\n")
	sb.WriteString("  \"actions\": [\n")
	sb.WriteString("    \"操作1的具体描述\",\n")
	sb.WriteString("    \"操作2的具体描述\",\n")
	sb.WriteString("    \"...\"\n")
	sb.WriteString("  ]\n")
	sb.WriteString("}\n\n")
	sb.WriteString("只需要返回JSON，不要包含其他内容。")

	return sb.String()
}

func (a *LangChainAgent) getStepActionPlanningSystemPrompt() string {
	return `你是一个UI自动化专家，擅长将抽象的步骤描述转换为具体的、可执行的UI操作序列。

你的任务是将用户提供的步骤描述转换为一系列具体的UI操作，每个操作都应该是：
1. 具体的：明确指出要操作的UI元素或区域
2. 可执行的：能够通过自动化工具直接执行
3. 有序的：操作之间有正确的执行顺序

请基于当前的应用状态和页面信息，提供准确的UI操作序列。`
}

func (a *LangChainAgent) parseStepActionPlanningResponse(response string) ([]string, error) {
	// Try to find JSON in the response
	jsonStart := strings.Index(response, "{")
	jsonEnd := strings.LastIndex(response, "}")
	if jsonStart == -1 || jsonEnd == -1 || jsonEnd <= jsonStart {
		return nil, fmt.Errorf("no JSON found in response")
	}

	jsonStr := response[jsonStart : jsonEnd+1]

	var result struct {
		Actions []string `json:"actions"`
	}

	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	if len(result.Actions) == 0 {
		return nil, fmt.Errorf("no actions found in response")
	}

	return result.Actions, nil
}

func (a *LangChainAgent) buildStepInputWithPlan(step string, stepIndex int, state *tools.ScreenState) string {
	var sb strings.Builder

	// === 总体目标 ===
	sb.WriteString(fmt.Sprintf("## 总体目标\n%s\n\n", a.log.Task))

	// === 当前执行任务 ===
	sb.WriteString(fmt.Sprintf("## 当前执行任务（步骤 %d/%d）\n%s\n\n", stepIndex+1, len(a.planSteps), step))

	// === 步骤完成标准（动态生成） ===
	sb.WriteString("## 本步骤完成标准\n")
	sb.WriteString(a.generateStepCompletionCriteria(step, state))
	sb.WriteString("\n\n")

	// === 已完成步骤 ===
	if stepIndex > 0 {
		sb.WriteString("## 已完成步骤\n")
		for i := 0; i < stepIndex; i++ {
			sb.WriteString(fmt.Sprintf("✓ 步骤%d: %s\n", i+1, a.planSteps[i]))
		}
		sb.WriteString("\n")
	}

	// === 后续待执行步骤 ===
	if stepIndex < len(a.planSteps)-1 {
		sb.WriteString("## 后续待执行步骤\n")
		for i := stepIndex + 1; i < len(a.planSteps); i++ {
			sb.WriteString(fmt.Sprintf("○ 步骤%d: %s\n", i+1, a.planSteps[i]))
		}
		sb.WriteString("\n")
	}

	// === 执行规则 ===
	sb.WriteString("## 执行规则\n")
	sb.WriteString("1. 专注完成当前步骤，不要提前执行后续步骤\n")
	sb.WriteString("2. 满足上述完成标准后，调用 finish() 表示步骤完成\n")
	sb.WriteString("3. 如果当前步骤无法完成（如目标不存在），使用 skip() 跳过\n")
	sb.WriteString("4. 每次只执行一个操作，等待页面响应后再决定下一步\n\n")

	// === 当前屏幕状态 ===
	sb.WriteString("## 当前屏幕状态\n")
	screenInfo := map[string]interface{}{
		"current_app": state.App,
	}
	if screenInfoJSON, err := json.Marshal(screenInfo); err == nil {
		sb.WriteString(string(screenInfoJSON))
		sb.WriteString("\n\n")
	}

	// Page source (VisioBot advantage - keep it)
	if pageSource, ok := state.Extras["page_source"].(string); ok && pageSource != "" {
		if len(pageSource) > 2000 {
			pageSource = pageSource[:2000] + "..."
		}
		sb.WriteString("页面结构:\n")
		sb.WriteString(pageSource)
		sb.WriteString("\n\n")
	}

	// Recent operation history (compact, last 3 only)
	if len(a.operationHistory) > 0 {
		sb.WriteString("## 最近操作记录\n")
		start := 0
		if len(a.operationHistory) > 3 {
			start = len(a.operationHistory) - 3
		}
		for i := start; i < len(a.operationHistory); i++ {
			op := a.operationHistory[i]
			sb.WriteString(fmt.Sprintf("- %s\n", truncateStr(op.Action, 80)))
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

// generateStepCompletionCriteria 根据步骤内容动态生成完成标准
func (a *LangChainAgent) generateStepCompletionCriteria(step string, state *tools.ScreenState) string {
	stepLower := strings.ToLower(step)
	var criteria strings.Builder

	// 检测步骤类型并生成对应的完成标准
	switch {
	case strings.Contains(stepLower, "打开") || strings.Contains(stepLower, "启动") || strings.Contains(stepLower, "进入") || strings.Contains(stepLower, "launch") || strings.Contains(stepLower, "open"):
		// 启动/打开应用类
		criteria.WriteString("✅ 当前应用已变为目标应用 → 调用 finish()\n")
		criteria.WriteString("✅ 已进入目标页面/界面 → 调用 finish()\n")
		criteria.WriteString("❌ 当前仍在桌面或其他应用 → 继续执行操作\n")
		// 检查当前应用是否已是目标
		if state.App != "" && state.App != "com.android.launcher" {
			criteria.WriteString(fmt.Sprintf("\n当前应用: %s，请判断是否为目标应用", state.App))
		}

	case strings.Contains(stepLower, "点击") || strings.Contains(stepLower, "tap") || strings.Contains(stepLower, "click"):
		// 点击类
		criteria.WriteString("✅ 按钮已被点击且页面有响应/跳转 → 调用 finish()\n")
		criteria.WriteString("✅ 已进入目标页面 → 调用 finish()\n")
		criteria.WriteString("❌ 页面无变化，点击可能未生效 → 重试或调整坐标\n")
		criteria.WriteString("❌ 找不到目标按钮 → 尝试滑动查找\n")

	case strings.Contains(stepLower, "输入") || strings.Contains(stepLower, "填写") || strings.Contains(stepLower, "设置为") || strings.Contains(stepLower, "type") || strings.Contains(stepLower, "input"):
		// 输入类
		criteria.WriteString("✅ 输入框已包含目标文本 → 调用 finish()\n")
		criteria.WriteString("❌ 输入框未聚焦 → 先点击输入框\n")
		criteria.WriteString("❌ 文本未输入完成 → 继续执行 Type 操作\n")

	case strings.Contains(stepLower, "保存") || strings.Contains(stepLower, "确认") || strings.Contains(stepLower, "提交") || strings.Contains(stepLower, "save") || strings.Contains(stepLower, "confirm"):
		// 保存/确认类
		criteria.WriteString("✅ 点击保存/确认按钮后页面跳转或提示成功 → 调用 finish()\n")
		criteria.WriteString("✅ 返回到上一页 → 调用 finish()\n")
		criteria.WriteString("❌ 仍在编辑页面 → 找到并点击保存按钮\n")

	case strings.Contains(stepLower, "返回") || strings.Contains(stepLower, "back"):
		// 返回类
		criteria.WriteString("✅ 已返回到上一页面 → 调用 finish()\n")
		criteria.WriteString("❌ 仍在当前页面 → 执行 Back 操作\n")

	case strings.Contains(stepLower, "滑动") || strings.Contains(stepLower, "下滑") || strings.Contains(stepLower, "上滑") || strings.Contains(stepLower, "swipe") || strings.Contains(stepLower, "scroll"):
		// 滑动类
		criteria.WriteString("✅ 已找到目标内容 → 调用 finish()\n")
		criteria.WriteString("❌ 未找到目标 → 继续滑动（最多3次）\n")
		criteria.WriteString("❌ 滑动3次后仍找不到 → 调用 skip()\n")

	default:
		// 默认通用标准
		criteria.WriteString("✅ 步骤描述的操作已完成，页面状态符合预期 → 调用 finish()\n")
		criteria.WriteString("❌ 操作未完成或页面未响应 → 继续执行\n")
		criteria.WriteString("❌ 无法完成此操作 → 调用 skip()\n")
	}

	return criteria.String()
}

func (a *LangChainAgent) buildInput(task string, state *tools.ScreenState) string {
	var sb strings.Builder

	// Task (Phone Agent style)
	sb.WriteString(fmt.Sprintf("任务: %s\n\n", task))

	// Screen Info (Phone Agent style)
	sb.WriteString("** Screen Info **\n")
	screenInfo := map[string]interface{}{
		"current_app": state.App,
	}
	if screenInfoJSON, err := json.Marshal(screenInfo); err == nil {
		sb.WriteString(string(screenInfoJSON))
		sb.WriteString("\n\n")
	}

	// Page source (VisioBot advantage)
	if state.PageSource != "" {
		pageSource := state.PageSource
		if len(pageSource) > 2000 {
			pageSource = pageSource[:2000] + "..."
		}
		sb.WriteString("页面源:\n")
		sb.WriteString(pageSource)
		sb.WriteString("\n\n")
	}

	// Recent operation history (compact)
	if len(a.operationHistory) > 0 {
		sb.WriteString("最近操作:\n")
		start := 0
		if len(a.operationHistory) > 3 {
			start = len(a.operationHistory) - 3
		}
		for i := start; i < len(a.operationHistory); i++ {
			op := a.operationHistory[i]
			sb.WriteString(fmt.Sprintf("- %s\n", truncateStr(op.Action, 80)))
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

func (a *LangChainAgent) parseAction(output string) *ParsedAction {
	action := &ParsedAction{
		Raw: output,
	}

	// Try to extract action name and args from output
	// Format 1: Action: XXX
	// Action Input: {...}
	lines := strings.Split(output, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Action:") {
			action.Name = strings.TrimSpace(strings.TrimPrefix(line, "Action:"))
		}
		if strings.HasPrefix(line, "Action Input:") {
			// Try to parse JSON input
			inputStr := strings.TrimSpace(strings.TrimPrefix(line, "Action Input:"))
			// Check next lines for JSON
			if inputStr == "" && i+1 < len(lines) {
				inputStr = strings.TrimSpace(lines[i+1])
			}
			if inputStr != "" {
				var args map[string]interface{}
				if err := json.Unmarshal([]byte(inputStr), &args); err == nil {
					action.Args = args
				}
			}
		}
	}

	// Format 2: Direct tool name + JSON args (e.g., "Wait\nWait\n{\"duration\": \"2s\"}")
	if action.Name == "" {
		lines := strings.Split(strings.TrimSpace(output), "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			// Check if line is a known tool name
			knownTools := []string{"Tap", "Swipe", "Type", "Launch", "Back", "Home", "Wait", "LongPress", "DoubleTap", "Finish", "Skip"}
			for _, tool := range knownTools {
				if line == tool {
					action.Name = tool
					break
				}
			}
			if action.Name != "" {
				break
			}
		}

		// Look for JSON args in remaining lines
		if action.Name != "" {
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "{") && strings.HasSuffix(line, "}") {
					var args map[string]interface{}
					if err := json.Unmarshal([]byte(line), &args); err == nil {
						action.Args = args
						break
					}
				}
			}
		}
	}

	// Format 3: Try to parse the entire output as JSON (for structured responses)
	if action.Name == "" && strings.HasPrefix(strings.TrimSpace(output), "{") {
		var response struct {
			Action string                 `json:"action"`
			Args   map[string]interface{} `json:"args"`
			Name   string                 `json:"name"`
			Params map[string]interface{} `json:"params"`
		}
		if err := json.Unmarshal([]byte(output), &response); err == nil {
			if response.Action != "" {
				// Convert action name to lowercase for consistent handling
				action.Name = strings.TrimSpace(strings.ToLower(response.Action))
				action.Args = response.Args
			} else if response.Name != "" {
				// Convert action name to lowercase for consistent handling
				action.Name = strings.TrimSpace(strings.ToLower(response.Name))
				action.Args = response.Params
				if action.Args == nil {
					action.Args = response.Args
				}
			}
		}
	}

	return action
}

// getSystemPrompt returns the system prompt based on language configuration.
func (a *LangChainAgent) getSystemPrompt() string {
	if a.config.SystemPrompt != "" {
		return a.config.SystemPrompt
	}
	lang := PromptLangChinese
	if a.config.Lang == "en" {
		lang = PromptLangEnglish
	}
	prompt, _ := FormatSystemPrompt(PromptConfig{
		Language: lang,
	})
	return prompt
}

// parseThinkAnswer parses <think> and <answer> tags from LLM response.
func (a *LangChainAgent) parseThinkAnswer(output string) (thinking, answer string) {
	// Extract <think>...</think>
	thinkStart := strings.Index(output, "<think>")
	thinkEnd := strings.Index(output, "</think>")
	if thinkStart != -1 && thinkEnd > thinkStart {
		thinking = strings.TrimSpace(output[thinkStart+7 : thinkEnd])
	}

	// Extract <answer>...</answer>
	answerStart := strings.Index(output, "<answer>")
	answerEnd := strings.Index(output, "</answer>")
	if answerStart != -1 && answerEnd > answerStart {
		answer = strings.TrimSpace(output[answerStart+8 : answerEnd])
	} else {
		// If no <answer> tag, use the whole output after </think>
		if thinkEnd != -1 {
			answer = strings.TrimSpace(output[thinkEnd+8:])
		} else {
			answer = strings.TrimSpace(output)
		}
	}

	return thinking, answer
}

// parseActionFromAnswer parses action command from the answer string.
// Supports format: do(action="Tap", element=[500, 300])
func (a *LangChainAgent) parseActionFromAnswer(answer string) *ParsedAction {
	action := &ParsedAction{
		Raw:  answer,
		Args: make(map[string]interface{}),
	}

	// Try to match do(...) format
	doStart := strings.Index(answer, "do(")
	if doStart != -1 {
		doEnd := strings.LastIndex(answer, ")")
		if doEnd > doStart {
			paramsStr := answer[doStart+3 : doEnd]
			action.Args = a.parseDoParams(paramsStr)
			if actionName, ok := action.Args["action"].(string); ok {
				// Convert action name to lowercase for consistent handling
				action.Name = strings.TrimSpace(strings.ToLower(actionName))
			}
		}
	} else if strings.HasPrefix(strings.TrimSpace(answer), "{") {
		// Try to parse as JSON format {"action": "skip"}
		var response struct {
			Action string `json:"action"`
		}
		if err := json.Unmarshal([]byte(answer), &response); err == nil {
			if response.Action != "" {
				// Convert action name to lowercase for consistent handling
				action.Name = strings.TrimSpace(strings.ToLower(response.Action))
			}
		}
	}

	// Try to match finish(...) format
	if strings.Contains(answer, "finish(") {
		action.Name = "finish"
		// Extract message if present
		finishStart := strings.Index(answer, "finish(")
		finishEnd := strings.LastIndex(answer, ")")
		if finishEnd > finishStart {
			paramsStr := answer[finishStart+7 : finishEnd]
			if msgStart := strings.Index(paramsStr, "message="); msgStart != -1 {
				msgContent := paramsStr[msgStart+8:]
				msgContent = strings.Trim(msgContent, "\"'")
				action.Args["message"] = msgContent
			}
		}
	}

	// Try to match skip(...) format
	if strings.Contains(answer, "skip(") {
		action.Name = "skip"
	}

	return action
}

// parseDoParams parses parameters from do() function call.
func (a *LangChainAgent) parseDoParams(paramsStr string) map[string]interface{} {
	result := make(map[string]interface{})

	// Parse action="xxx"
	if actionStart := strings.Index(paramsStr, "action="); actionStart != -1 {
		rest := paramsStr[actionStart+7:]
		if rest[0] == '"' {
			end := strings.Index(rest[1:], "\"")
			if end != -1 {
				result["action"] = rest[1 : end+1]
			}
		}
	}

	// Parse element=[x, y]
	if elemStart := strings.Index(paramsStr, "element="); elemStart != -1 {
		rest := paramsStr[elemStart+8:]
		if rest[0] == '[' {
			end := strings.Index(rest, "]")
			if end != -1 {
				coordStr := rest[1:end]
				parts := strings.Split(coordStr, ",")
				if len(parts) >= 2 {
					var coords []int
					for _, p := range parts {
						p = strings.TrimSpace(p)
						if v, err := strconv.Atoi(p); err == nil {
							coords = append(coords, v)
						}
					}
					result["element"] = coords
				}
			}
		}
	}

	// Parse start=[x, y] for swipe
	if startIdx := strings.Index(paramsStr, "start="); startIdx != -1 {
		rest := paramsStr[startIdx+6:]
		if rest[0] == '[' {
			end := strings.Index(rest, "]")
			if end != -1 {
				coordStr := rest[1:end]
				parts := strings.Split(coordStr, ",")
				if len(parts) >= 2 {
					var coords []int
					for _, p := range parts {
						p = strings.TrimSpace(p)
						if v, err := strconv.Atoi(p); err == nil {
							coords = append(coords, v)
						}
					}
					result["start"] = coords
				}
			}
		}
	}

	// Parse end=[x, y] for swipe
	if endIdx := strings.Index(paramsStr, "end="); endIdx != -1 {
		rest := paramsStr[endIdx+4:]
		if rest[0] == '[' {
			end := strings.Index(rest, "]")
			if end != -1 {
				coordStr := rest[1:end]
				parts := strings.Split(coordStr, ",")
				if len(parts) >= 2 {
					var coords []int
					for _, p := range parts {
						p = strings.TrimSpace(p)
						if v, err := strconv.Atoi(p); err == nil {
							coords = append(coords, v)
						}
					}
					result["end"] = coords
				}
			}
		}
	}

	// Parse text="xxx"
	if textStart := strings.Index(paramsStr, "text="); textStart != -1 {
		rest := paramsStr[textStart+5:]
		if rest[0] == '"' {
			end := strings.Index(rest[1:], "\"")
			if end != -1 {
				result["text"] = rest[1 : end+1]
			}
		}
	}

	// Parse app="xxx"
	if appStart := strings.Index(paramsStr, "app="); appStart != -1 {
		rest := paramsStr[appStart+4:]
		if rest[0] == '"' {
			end := strings.Index(rest[1:], "\"")
			if end != -1 {
				result["app"] = rest[1 : end+1]
			}
		}
	}

	// Parse duration="xxx"
	if durStart := strings.Index(paramsStr, "duration="); durStart != -1 {
		rest := paramsStr[durStart+9:]
		if rest[0] == '"' {
			end := strings.Index(rest[1:], "\"")
			if end != -1 {
				result["duration"] = rest[1 : end+1]
			}
		}
	}

	return result
}

// executeAction executes a parsed action using the runner.
func (a *LangChainAgent) executeAction(ctx context.Context, action *ParsedAction) (bool, string, map[string]interface{}) {
	if a.runner == nil {
		zap.L().Warn("runner is nil, cannot execute action")
		return false, "runner is nil", nil
	}

	var err error
	var output map[string]interface{}

	// If runner is our adapter, clear cached output before executing.
	if ra, ok := a.runner.(*RunnerAdapter); ok {
		ra.ClearLastOutput()
	}
	switch action.Name {
	case "tap":
		if elem, ok := action.Args["element"].([]int); ok && len(elem) >= 2 {
			err = a.runner.Tap(ctx, elem[0], elem[1])
		}
	case "swipe":
		start, _ := action.Args["start"].([]int)
		end, _ := action.Args["end"].([]int)
		if len(start) >= 2 && len(end) >= 2 {
			err = a.runner.Swipe(ctx, start[0], start[1], end[0], end[1])
		}
	case "type":
		if text, ok := action.Args["text"].(string); ok {
			err = a.runner.Type(ctx, text)
		}
	case "launch":
		if app, ok := action.Args["app"].(string); ok {
			// If app is not a package name (no dot), resolve it first
			if !strings.Contains(app, ".") {
				resolvedPkg, resolveErr := a.resolveAppPackage(ctx, app)
				if resolveErr != nil {
					zap.L().Error("failed to resolve app package", zap.String("app", app), zap.Error(resolveErr))
					err = resolveErr
					break
				} else if resolvedPkg != "" {
					zap.L().Info("resolved app to package", zap.String("app", app), zap.String("package", resolvedPkg))
					app = resolvedPkg
				}
			}
			err = a.runner.Launch(ctx, app)

			// Update the task's package_name in database if taskID is set
			if a.taskID != "" && app != "" {
				zap.L().Info("updating task package_name", zap.String("task_id", a.taskID), zap.String("package_name", app))
				if global.DB != nil {
					// Update the package_name in uiagent_tasks table
					if updateErr := global.DB.Model(&model.UIAgentTask{}).Where("task_id = ?", a.taskID).Update("package_name", app).Error; updateErr != nil {
						zap.L().Warn("failed to update task package_name", zap.Error(updateErr), zap.String("task_id", a.taskID))
					} else {
						zap.L().Info("task package_name updated successfully", zap.String("task_id", a.taskID), zap.String("package_name", app))
					}
				}
			}
		}
	case "back":
		err = a.runner.Back(ctx)
	case "home":
		err = a.runner.Home(ctx)
	case "wait":
		duration := 2000 // default 2 seconds
		if durStr, ok := action.Args["duration"].(string); ok {
			// Parse "x seconds" format
			if strings.Contains(durStr, "second") {
				parts := strings.Fields(durStr)
				if len(parts) > 0 {
					if v, e := strconv.Atoi(parts[0]); e == nil {
						duration = v * 1000
					}
				}
			}
		}
		err = a.runner.Wait(ctx, duration)
	case "long press":
		if elem, ok := action.Args["element"].([]int); ok && len(elem) >= 2 {
			err = a.runner.LongPress(ctx, elem[0], elem[1], 1000)
		}
	case "double tap":
		if elem, ok := action.Args["element"].([]int); ok && len(elem) >= 2 {
			err = a.runner.DoubleTap(ctx, elem[0], elem[1])
		}
	}
	// Capture runner output (adb_command/adb_output/etc.) if available.
	if ra, ok := a.runner.(*RunnerAdapter); ok {
		output = ra.LastOutput()
	}

	if err != nil {
		zap.L().Error("action execution failed", zap.String("action", action.Name), zap.Error(err))
		return false, err.Error(), output
	}
	return true, "", output
}

// resolveAppPackage resolves an app name to its package name by querying installed apps and LLM.
func (a *LangChainAgent) resolveAppPackage(ctx context.Context, appName string) (string, error) {
	if a.platform == nil {
		return "", fmt.Errorf("platform is nil")
	}

	// First try: Use local app packages mapping as fallback
	if pkg, ok := AppPackages[strings.ToLower(appName)]; ok {
		zap.L().Info("resolved app using local mapping", zap.String("app", appName), zap.String("package", pkg))
		return pkg, nil
	}
	// Try case-insensitive match
	for k, v := range AppPackages {
		if strings.EqualFold(k, appName) {
			zap.L().Info("resolved app using local mapping (case-insensitive)", zap.String("app", appName), zap.String("package", v))
			return v, nil
		}
	}

	// Second try: Get installed apps from device
	installedApps, err := a.platform.GetInstalledApps(ctx)
	if err != nil {
		zap.L().Warn("failed to get installed apps", zap.Error(err))
		return "", err
	}

	// Build app list for LLM
	var appList strings.Builder
	appList.WriteString("已安装的应用列表：\n")
	for name, pkg := range installedApps {
		appList.WriteString(fmt.Sprintf("- %s: %s\n", name, pkg))
	}

	// Ask LLM to find the matching package
	prompt := fmt.Sprintf(`用户想要启动应用"%s"，请从以下已安装应用列表中找出对应的包名。

%s

请只返回包名，不要返回其他内容。如果找不到匹配的应用，返回"NOT_FOUND"。`, appName, appList.String())

	messages := []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeSystem, "你是一个应用包名解析助手，根据用户提供的应用名称和已安装应用列表，返回对应的包名。"),
		llms.TextParts(llms.ChatMessageTypeHuman, prompt),
	}

	llmResult, err := a.llm.GenerateContent(ctx, messages, llms.WithTemperature(0))
	if err != nil {
		zap.L().Error("LLM call failed for package resolution", zap.Error(err))
		return "", err
	}

	// Extract response
	response := ""
	if len(llmResult.Choices) > 0 {
		response = strings.TrimSpace(llmResult.Choices[0].Content)
	}

	zap.L().Info("LLM resolved package", zap.String("app", appName), zap.String("response", response))

	if response == "NOT_FOUND" || response == "" {
		return "", fmt.Errorf("package not found for app: %s", appName)
	}

	// Validate the response looks like a package name
	if strings.Contains(response, ".") {
		return response, nil
	}

	return "", fmt.Errorf("invalid package name returned: %s", response)
}

// getQiniuConfigFromDB reads Qiniu configuration from database
func (a *LangChainAgent) getQiniuConfigFromDB() *config.Qiniu {
	if global.DB == nil {
		zap.L().Warn("database not initialized, cannot get Qiniu config")
		return nil
	}

	var dbConfig model.QiniuConfig
	if err := global.DB.First(&dbConfig).Error; err != nil {
		zap.L().Warn("failed to get Qiniu config from database", zap.Error(err))
		return nil
	}

	// Convert model.QiniuConfig to config.Qiniu
	return &config.Qiniu{
		Zone:          dbConfig.Zone,
		Bucket:        dbConfig.Bucket,
		ImgPath:       dbConfig.ImgPath,
		AccessKey:     dbConfig.AccessKey,
		SecretKey:     dbConfig.SecretKey,
		UseHTTPS:      dbConfig.UseHTTPS,
		UseCdnDomains: dbConfig.UseCdnDomains,
		Folder:        dbConfig.Folder,
		ExpireDays:    dbConfig.ExpireDays,
	}
}

// streamCallbackHandler handles streaming callbacks.
type streamCallbackHandler struct {
	callbacks.SimpleHandler
	onToken func(string)
}

func (h *streamCallbackHandler) HandleLLMGenerateContentStart(ctx context.Context, ms []llms.MessageContent) {
	// Called when LLM generation starts
}

func (h *streamCallbackHandler) HandleStreamingFunc(ctx context.Context, chunk []byte) {
	if h.onToken != nil {
		h.onToken(string(chunk))
	}
}

// Helper functions

// buildDoMessage builds a do() function call message from action name and parameters
func buildDoMessage(actionName string, actionArgs map[string]interface{}) string {
	if actionName == "" {
		return ""
	}

	var params []string
	for key, value := range actionArgs {
		if str, ok := value.(string); ok {
			params = append(params, fmt.Sprintf("%s=\"%s\"", key, str))
		} else {
			// For non-string values (like coordinates), convert to JSON format
			if jsonBytes, err := json.Marshal(value); err == nil {
				params = append(params, fmt.Sprintf("%s=%s", key, string(jsonBytes)))
			}
		}
	}

	return fmt.Sprintf("do(%s)", strings.Join(params, ", "))
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
