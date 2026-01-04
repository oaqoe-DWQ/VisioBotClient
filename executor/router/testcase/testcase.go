package testcase

import (
	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/service"
)

type RouterGroup struct{}

func (r *RouterGroup) InitTestCaseRouter(Router *gin.RouterGroup) {
	testCaseRouter := Router.Group("testcases")
	testCaseService := service.ServiceGroupApp.TestCase
	uiCaseService := service.ServiceGroupApp.UICase
	{
		testCaseRouter.POST("/from-task/:taskId", testCaseService.CreateFromTask) // POST /api/v1/testcases/from-task/:taskId
		testCaseRouter.POST("/:id/execute", uiCaseService.ExecuteCaseFromDB)      // POST /api/v1/testcases/:id/execute
	}
}
