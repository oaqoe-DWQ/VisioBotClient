package testreport

import (
	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/service"
)

type RouterGroup struct{}

func (r *RouterGroup) InitTestReportRouter(Router *gin.RouterGroup) {
	testReportRouter := Router.Group("test-reports")
	testReportService := service.ServiceGroupApp.TestReport
	{
		testReportRouter.GET("", testReportService.ListReports)             // GET /api/v1/test-reports
		testReportRouter.GET("/:id", testReportService.GetReport)           // GET /api/v1/test-reports/:id
		testReportRouter.POST("/:id/stop", testReportService.StopExecution) // POST /api/v1/test-reports/:id/stop
		testReportRouter.DELETE("/:id", testReportService.DeleteReport)     // DELETE /api/v1/test-reports/:id
	}
}
