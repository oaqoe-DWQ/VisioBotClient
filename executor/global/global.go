package global

import (
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/config"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	// Config
	GVA_VP *viper.Viper

	// GVA_LOG/Log are zap loggers. We reuse the logger initialized by lingce/server (global.GVA_LOG).
	// - Prefer using Log in new code.
	// - GVA_LOG is kept for consistency with lingce/server naming.
	GVA_LOG *zap.Logger
	Log     *zap.Logger

	Config *config.Config

	// Server
	GVA_ENGINE *gin.Engine

	// Runtime info
	ExecutorPort  int
	ExecutorToken string
	// Version info
	Version        string
	VersionEndTime time.Time

	// Task management
	TaskManager *TaskManagerType

	// Database
	DB *gorm.DB

	// Current model ID
	CurrentModelID uint
)

// TaskManagerType manages running tasks
type TaskManagerType struct {
	mu    sync.RWMutex
	tasks map[string]*TaskInfo
}

// TaskInfo contains runtime information about a task
type TaskInfo struct {
	ID        string
	Status    string
	StopChan  chan struct{}
	EventChan chan interface{}
}

func init() {
	TaskManager = &TaskManagerType{
		tasks: make(map[string]*TaskInfo),
	}
}

func (tm *TaskManagerType) AddTask(id string, info *TaskInfo) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.tasks[id] = info
}

func (tm *TaskManagerType) GetTask(id string) (*TaskInfo, bool) {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	task, ok := tm.tasks[id]
	return task, ok
}

func (tm *TaskManagerType) RemoveTask(id string) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	delete(tm.tasks, id)
}

func (tm *TaskManagerType) ListTasks() []string {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	ids := make([]string, 0, len(tm.tasks))
	for id := range tm.tasks {
		ids = append(ids, id)
	}
	return ids
}
