package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/tmc/langchaingo/tools"
)

// Ensure all interaction tools implement the Tool interface
var (
	_ tools.Tool = (*TakeoverTool)(nil)
	_ tools.Tool = (*NoteTool)(nil)
	_ tools.Tool = (*InteractTool)(nil)
)

// InteractionCallback defines callback functions for user interaction
type InteractionCallback struct {
	// OnTakeoverRequest is called when takeover is requested
	// Returns true when user resumes control
	OnTakeoverRequest func(taskID string, stepIndex int, message string) (bool, error)

	// OnInteractRequest is called when user choice is needed
	// Returns the user's choice
	OnInteractRequest func(taskID string, stepIndex int, message string, options []string) (string, error)

	// OnNoteSaved is called when a note is saved
	OnNoteSaved func(taskID string, stepIndex int, note string)
}

// DefaultInteractionCallback provides default implementations
var DefaultInteractionCallback = &InteractionCallback{
	OnTakeoverRequest: func(taskID string, stepIndex int, message string) (bool, error) {
		// Default: auto-resume after timeout
		return true, nil
	},
	OnInteractRequest: func(taskID string, stepIndex int, message string, options []string) (string, error) {
		// Default: return first option
		if len(options) > 0 {
			return options[0], nil
		}
		return "", fmt.Errorf("no options provided")
	},
	OnNoteSaved: func(taskID string, stepIndex int, note string) {
		// Default: do nothing
	},
}

// InteractionManager manages interaction state and callbacks
type InteractionManager struct {
	mu        sync.RWMutex
	callback  *InteractionCallback
	taskID    string
	stepIndex int
	notes     []string // Collected notes for the current task
}

// GlobalInteractionManager is the singleton instance
var GlobalInteractionManager = &InteractionManager{
	callback: DefaultInteractionCallback,
	notes:    make([]string, 0),
}

// SetCallback sets the interaction callback
func (m *InteractionManager) SetCallback(cb *InteractionCallback) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callback = cb
}

// SetTaskContext sets the current task context
func (m *InteractionManager) SetTaskContext(taskID string, stepIndex int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.taskID = taskID
	m.stepIndex = stepIndex
}

// GetNotes returns all collected notes
func (m *InteractionManager) GetNotes() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]string{}, m.notes...)
}

// ClearNotes clears all collected notes
func (m *InteractionManager) ClearNotes() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notes = make([]string, 0)
}

// AddNote adds a note to the collection
func (m *InteractionManager) AddNote(note string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notes = append(m.notes, note)
}

// TakeoverTool requests user to take over control
type TakeoverTool struct {
	TaskID    string
	StepIndex int
}

func (t *TakeoverTool) Name() string {
	return "Take_over"
}

func (t *TakeoverTool) Description() string {
	return `请求用户接管控制。用于需要人工介入的场景，如登录验证、人脸识别、短信验证码等。
输入格式: {"message": "需要用户介入的原因说明"}
系统会通过WebSocket通知用户，并等待用户完成操作后恢复执行。`
}

func (t *TakeoverTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Message string `json:"message"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	if params.Message == "" {
		params.Message = "需要用户接管"
	}

	// Get callback
	GlobalInteractionManager.mu.RLock()
	callback := GlobalInteractionManager.callback
	taskID := GlobalInteractionManager.taskID
	stepIndex := GlobalInteractionManager.stepIndex
	GlobalInteractionManager.mu.RUnlock()

	if callback == nil || callback.OnTakeoverRequest == nil {
		// No callback registered, wait for default timeout
		time.Sleep(30 * time.Second)
		return FormatSuccess("TAKEOVER_COMPLETED: 用户接管超时，自动恢复"), nil
	}

	// Call the callback (this will trigger WebSocket notification and wait)
	resumed, err := callback.OnTakeoverRequest(taskID, stepIndex, params.Message)
	if err != nil {
		return FormatError(fmt.Errorf("takeover request failed: %w", err)), nil
	}

	if resumed {
		return FormatSuccess(fmt.Sprintf("TAKEOVER_COMPLETED: %s", params.Message)), nil
	}

	return FormatError(fmt.Errorf("takeover was cancelled")), nil
}

// NoteTool records page content for later summarization
type NoteTool struct{}

func (t *NoteTool) Name() string {
	return "Note"
}

func (t *NoteTool) Description() string {
	return `记录当前页面内容以便后续总结。用于信息收集类任务。
输入格式: {"message": "要记录的内容"}
记录的内容会保存到任务上下文中，可在任务结束时进行汇总。`
}

func (t *NoteTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Message string `json:"message"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	if params.Message == "" {
		return FormatError(fmt.Errorf("message is required")), nil
	}

	// Add note to collection
	GlobalInteractionManager.AddNote(params.Message)

	// Get callback
	GlobalInteractionManager.mu.RLock()
	callback := GlobalInteractionManager.callback
	taskID := GlobalInteractionManager.taskID
	stepIndex := GlobalInteractionManager.stepIndex
	GlobalInteractionManager.mu.RUnlock()

	// Notify via callback if available
	if callback != nil && callback.OnNoteSaved != nil {
		callback.OnNoteSaved(taskID, stepIndex, params.Message)
	}

	return FormatSuccess(fmt.Sprintf("NOTE_SAVED: %s", truncateForDisplay(params.Message, 100))), nil
}

// InteractTool asks user to make a choice
type InteractTool struct {
	TaskID    string
	StepIndex int
}

func (t *InteractTool) Name() string {
	return "Interact"
}

func (t *InteractTool) Description() string {
	return `当有多个选项需要用户选择时使用。系统会通过WebSocket向用户展示选项并等待选择。
输入格式: {"message": "选择说明", "options": ["选项1", "选项2", "选项3"]}
返回用户选择的选项内容。`
}

func (t *InteractTool) Call(ctx context.Context, input string) (string, error) {
	var params struct {
		Message string   `json:"message"`
		Options []string `json:"options"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return FormatError(fmt.Errorf("invalid input: %w", err)), nil
	}

	if params.Message == "" {
		params.Message = "请选择一个选项"
	}

	if len(params.Options) == 0 {
		return FormatError(fmt.Errorf("options are required")), nil
	}

	// Get callback
	GlobalInteractionManager.mu.RLock()
	callback := GlobalInteractionManager.callback
	taskID := GlobalInteractionManager.taskID
	stepIndex := GlobalInteractionManager.stepIndex
	GlobalInteractionManager.mu.RUnlock()

	if callback == nil || callback.OnInteractRequest == nil {
		// No callback registered, return first option
		return FormatSuccess(fmt.Sprintf("USER_CHOICE: %s (默认选择)", params.Options[0])), nil
	}

	// Call the callback (this will trigger WebSocket notification and wait)
	choice, err := callback.OnInteractRequest(taskID, stepIndex, params.Message, params.Options)
	if err != nil {
		return FormatError(fmt.Errorf("interaction request failed: %w", err)), nil
	}

	return FormatSuccess(fmt.Sprintf("USER_CHOICE: %s", choice)), nil
}

// CreateInteractionTools creates interaction tools for a task
func CreateInteractionTools(taskID string, stepIndex int) []tools.Tool {
	return []tools.Tool{
		&TakeoverTool{TaskID: taskID, StepIndex: stepIndex},
		&NoteTool{},
		&InteractTool{TaskID: taskID, StepIndex: stepIndex},
	}
}

// Helper function
func truncateForDisplay(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
