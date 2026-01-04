package uiagent

import (
	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/service"
)

type RouterGroup struct{}

func (r *RouterGroup) InitUIAgentRouter(Router *gin.RouterGroup) {
	uiAgentRouter := Router.Group("uiagent")
	uiAgentService := service.ServiceGroupApp.UIAgent
	{
		uiAgentRouter.POST("/run", uiAgentService.RunUIAgent)          // POST /api/v1/uiagent/run
		uiAgentRouter.POST("/step", uiAgentService.StepUIAgent)        // POST /api/v1/uiagent/step
		uiAgentRouter.GET("/tasks", uiAgentService.ListTasks)          // GET /api/v1/uiagent/tasks
		uiAgentRouter.GET("/tasks/:id", uiAgentService.GetTask)        // GET /api/v1/uiagent/tasks/:id
		uiAgentRouter.POST("/tasks/:id/stop", uiAgentService.StopTask) // POST /api/v1/uiagent/tasks/:id/stop
	}
}
