package device

import (
	"github.com/gin-gonic/gin"
	"github.com/lingcetech/visiobotclient/executor/service"
)

type RouterGroup struct{}

func (r *RouterGroup) InitDeviceRouter(Router *gin.RouterGroup) {
	deviceRouter := Router.Group("devices")
	deviceService := service.ServiceGroupApp.Device
	{
		deviceRouter.GET("", deviceService.ListDevices)                                // GET /api/v1/devices
		deviceRouter.GET("/:serial", deviceService.GetDevice)                          // GET /api/v1/devices/:serial
		deviceRouter.POST("/:serial/connect", deviceService.ConnectDevice)             // POST /api/v1/devices/:serial/connect
		deviceRouter.POST("/:serial/enable_tcpip", deviceService.EnableTCPIP)          // POST /api/v1/devices/:serial/enable_tcpip
		deviceRouter.POST("/:serial/name", deviceService.UpdateDeviceName)             // POST /api/v1/devices/:serial/name
		deviceRouter.POST("/remote/connect", deviceService.ConnectRemote)              // POST /api/v1/devices/remote/connect
		deviceRouter.GET("/:serial/screenshot", deviceService.Screenshot)              // GET /api/v1/devices/:serial/screenshot
		deviceRouter.GET("/:serial/screenshot/stream", deviceService.ScreenshotStream) // GET /api/v1/devices/:serial/screenshot/stream
	}
}
