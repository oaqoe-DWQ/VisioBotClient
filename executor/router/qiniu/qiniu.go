package qiniu

import (
	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/service"
)

type RouterGroup struct{}

func (r *RouterGroup) InitQiniuRouter(Router *gin.RouterGroup) {
	qiniuRouter := Router.Group("qiniu")
	qiniuService := service.ServiceGroupApp.Qiniu
	{
		qiniuRouter.GET("", qiniuService.GetQiniuConfig)    // GET /api/v1/qiniu
		qiniuRouter.PUT("", qiniuService.UpdateQiniuConfig) // PUT /api/v1/qiniu
	}
}
