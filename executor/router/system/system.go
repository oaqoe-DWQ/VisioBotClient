package system

import (
	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/service"
)

type RouterGroup struct{}

func (r *RouterGroup) InitSystemRouter(Router *gin.RouterGroup) {
	systemRouter := Router.Group("system")
	systemService := service.ServiceGroupApp.System
	{
		systemRouter.GET("config", systemService.GetSystemInfo)
		systemRouter.PUT("adb", systemService.UpdateADBConfig)
		systemRouter.GET("adb/env", systemService.GetADBEnvPath)
	}
}
