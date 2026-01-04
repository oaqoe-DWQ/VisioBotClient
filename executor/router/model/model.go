package model

import (
	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/service"
)

type RouterGroup struct{}

func (r *RouterGroup) InitModelRouter(Router *gin.RouterGroup) {
	modelRouter := Router.Group("models")
	modelService := service.ServiceGroupApp.Model
	{
		modelRouter.GET("", modelService.ListModels)                          // GET /api/v1/models
		modelRouter.GET("/default", modelService.GetDefaultModel)             // GET /api/v1/models/default
		modelRouter.GET("/:id", modelService.GetModel)                        // GET /api/v1/models/:id
		modelRouter.POST("", modelService.CreateModel)                        // POST /api/v1/models
		modelRouter.PUT("/:id", modelService.UpdateModel)                     // PUT /api/v1/models/:id
		modelRouter.DELETE("/:id", modelService.DeleteModel)                  // DELETE /api/v1/models/:id
		modelRouter.POST("/:id/test/connection", modelService.TestConnection) // POST /api/v1/models/:id/test/connection
		modelRouter.POST("/:id/test/request", modelService.TestRequest)       // POST /api/v1/models/:id/test/request
		modelRouter.POST("/:id/debug", modelService.DebugChat)                // POST /api/v1/models/:id/debug
		modelRouter.POST("/:id/default", modelService.SetDefaultModel)        // POST /api/v1/models/:id/default
	}
}
