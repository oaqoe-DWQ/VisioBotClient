package uicase

import (
	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/service"
)

type RouterGroup struct{}

// InitUICaseRouter registers UI case endpoints.
func (r *RouterGroup) InitUICaseRouter(Router *gin.RouterGroup) {
	uiCaseRouter := Router.Group("uiagent/cases")
	uiCaseService := service.ServiceGroupApp.UICase
	{
		uiCaseRouter.GET("", uiCaseService.ListCases)                      // GET /api/v1/uiagent/cases
		uiCaseRouter.GET("/:id", uiCaseService.GetCase)                    // GET /api/v1/uiagent/cases/:id
		uiCaseRouter.DELETE("/:id", uiCaseService.DeleteCase)              // DELETE /api/v1/uiagent/cases/:id
		uiCaseRouter.POST("/:id/replay", uiCaseService.ReplayCase)         // POST /api/v1/uiagent/cases/:id/replay
		uiCaseRouter.POST("/:id/execute", uiCaseService.ExecuteCaseFromDB) // POST /api/v1/uiagent/cases/:id/execute
		uiCaseRouter.POST("/:id/stop", uiCaseService.StopCaseExecution)    // POST /api/v1/uiagent/cases/:id/stop
	}
}
