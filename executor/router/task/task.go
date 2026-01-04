package task

import (
	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/service"
)

type RouterGroup struct{}

func (r *RouterGroup) InitTaskRouter(Router *gin.RouterGroup) {
	taskRouter := Router.Group("tasks")
	taskService := service.ServiceGroupApp.Task
	{
		taskRouter.POST("", taskService.CreateTask)                // POST /api/v1/tasks
		taskRouter.GET("", taskService.ListTasks)                  // GET /api/v1/tasks
		taskRouter.GET("/:id", taskService.GetTask)                // GET /api/v1/tasks/:id
		taskRouter.POST("/:id/run", taskService.RunTask)           // POST /api/v1/tasks/:id/run
		taskRouter.POST("/:id/step", taskService.StepTask)         // POST /api/v1/tasks/:id/step
		taskRouter.POST("/:id/stop", taskService.StopTask)         // POST /api/v1/tasks/:id/stop
		taskRouter.GET("/:id/artifacts", taskService.GetArtifacts) // GET /api/v1/tasks/:id/artifacts
	}
}
