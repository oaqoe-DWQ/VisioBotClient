package testsuite

import (
	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/service"
)

type RouterGroup struct{}

func (r *RouterGroup) InitTestSuiteRouter(Router *gin.RouterGroup) {
	suiteRouter := Router.Group("test-suites")
	suiteService := service.ServiceGroupApp.TestSuite
	{
		// CRUD
		suiteRouter.POST("", suiteService.CreateSuite)       // POST /api/v1/test-suites
		suiteRouter.GET("", suiteService.ListSuites)         // GET /api/v1/test-suites
		suiteRouter.GET("/:id", suiteService.GetSuite)       // GET /api/v1/test-suites/:id
		suiteRouter.PUT("/:id", suiteService.UpdateSuite)    // PUT /api/v1/test-suites/:id
		suiteRouter.DELETE("/:id", suiteService.DeleteSuite) // DELETE /api/v1/test-suites/:id
		// case management
		suiteRouter.POST("/:id/add-case", suiteService.AddCaseToSuite)         // POST /api/v1/test-suites/:id/add-case
		suiteRouter.POST("/:id/remove-case", suiteService.RemoveCaseFromSuite) // POST /api/v1/test-suites/:id/remove-case
		// execute suite by body or by id
		suiteRouter.POST("/execute", suiteService.ExecuteTestSuite)     // POST /api/v1/test-suites/execute
		suiteRouter.POST("/:id/execute", suiteService.ExecuteSuiteByID) // POST /api/v1/test-suites/:id/execute
	}
}
