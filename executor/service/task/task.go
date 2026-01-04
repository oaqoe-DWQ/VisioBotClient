package task

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/lingcetech/visiobotclient/executor/model"
)

type TaskService struct {
	mu    sync.RWMutex
	tasks map[string]*model.Task
}

var taskStore = &TaskService{
	tasks: make(map[string]*model.Task),
}

// CreateTask creates a new task
func (s *TaskService) CreateTask(c *gin.Context) {
	var req model.CreateTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	task := &model.Task{
		ID:        uuid.New().String(),
		Prompt:    req.Prompt,
		DeviceID:  req.DeviceID,
		Platform:  req.Platform,
		Status:    model.TaskStatusQueued,
		MaxSteps:  req.MaxSteps,
		Timeout:   req.Timeout,
		CreatedAt: time.Now(),
		Config:    req.Config,
		Steps:     make([]model.Step, 0),
	}

	// Set defaults
	if task.MaxSteps == 0 {
		task.MaxSteps = 50
	}
	if task.Timeout == 0 {
		task.Timeout = 300 // 5 minutes
	}

	taskStore.mu.Lock()
	taskStore.tasks[task.ID] = task
	taskStore.mu.Unlock()

	c.JSON(http.StatusCreated, model.TaskResponse{
		Task:    task,
		Message: "task created",
	})
}

// ListTasks returns all tasks
func (s *TaskService) ListTasks(c *gin.Context) {
	taskStore.mu.RLock()
	tasks := make([]*model.Task, 0, len(taskStore.tasks))
	for _, task := range taskStore.tasks {
		tasks = append(tasks, task)
	}
	taskStore.mu.RUnlock()

	c.JSON(http.StatusOK, model.TaskListResponse{
		Tasks: tasks,
		Total: len(tasks),
	})
}

// GetTask returns a specific task
func (s *TaskService) GetTask(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	taskStore.mu.RLock()
	task, ok := taskStore.tasks[id]
	taskStore.mu.RUnlock()

	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	c.JSON(http.StatusOK, model.TaskResponse{Task: task})
}

// RunTask starts executing a task
func (s *TaskService) RunTask(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	taskStore.mu.Lock()
	task, ok := taskStore.tasks[id]
	if !ok {
		taskStore.mu.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	if task.Status == model.TaskStatusRunning {
		taskStore.mu.Unlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "task is already running"})
		return
	}

	now := time.Now()
	task.Status = model.TaskStatusRunning
	task.StartedAt = &now
	taskStore.mu.Unlock()

	// Start task execution
	if err := Executor.Run(task); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, model.TaskResponse{
		Task:    task,
		Message: "task started",
	})
}

// StepTask executes a single step
func (s *TaskService) StepTask(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	taskStore.mu.RLock()
	task, ok := taskStore.tasks[id]
	taskStore.mu.RUnlock()

	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	// TODO: Execute single step
	// This will be implemented when integrating with uixt drivers

	c.JSON(http.StatusOK, model.TaskResponse{
		Task:    task,
		Message: "step executed",
	})
}

// StopTask stops a running task
func (s *TaskService) StopTask(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	taskStore.mu.Lock()
	task, ok := taskStore.tasks[id]
	if !ok {
		taskStore.mu.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	if task.Status != model.TaskStatusRunning {
		taskStore.mu.Unlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "task is not running"})
		return
	}
	taskStore.mu.Unlock()

	// Stop via executor
	if err := Executor.Stop(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	now := time.Now()
	taskStore.mu.Lock()
	task.Status = model.TaskStatusStopped
	task.CompletedAt = &now
	taskStore.mu.Unlock()

	c.JSON(http.StatusOK, model.TaskResponse{
		Task:    task,
		Message: "task stopped",
	})
}

// GetArtifacts returns task artifacts (screenshots, logs)
func (s *TaskService) GetArtifacts(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id is required"})
		return
	}

	taskStore.mu.RLock()
	task, ok := taskStore.tasks[id]
	taskStore.mu.RUnlock()

	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}

	// Collect screenshots from steps
	screenshots := make([]string, 0)
	for _, step := range task.Steps {
		if step.Screenshot != "" {
			screenshots = append(screenshots, step.Screenshot)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"task_id":     id,
		"screenshots": screenshots,
	})
}

// CleanupRunningTasks stops all running or paused tasks (called on service startup)
func CleanupRunningTasks() int {
	taskStore.mu.Lock()
	defer taskStore.mu.Unlock()

	count := 0
	now := time.Now()

	for _, task := range taskStore.tasks {
		// Stop tasks that are running or paused
		if task.Status == model.TaskStatusRunning || task.Status == model.TaskStatusPaused {
			task.Status = model.TaskStatusStopped
			task.CompletedAt = &now
			count++
		}
	}

	return count
}
