package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
)

func registerChannelMonitorRoutes(apiRouter *gin.RouterGroup) {
	adminRoute := apiRouter.Group("/monitor/channel")
	adminRoute.Use(middleware.AdminAuth())
	{
		adminRoute.GET("/", controller.GetAllChannelMonitors)
		adminRoute.GET("/metrics", controller.GetPricingGroupMetrics)
		adminRoute.POST("/", controller.CreateChannelMonitor)
		adminRoute.GET("/:id", controller.GetChannelMonitor)
		adminRoute.PUT("/:id", controller.UpdateChannelMonitor)
		adminRoute.POST("/:id/run", controller.RunChannelMonitor)
		adminRoute.GET("/:id/history", controller.GetChannelMonitorHistory)
	}

	userRoute := apiRouter.Group("/group-status")
	userRoute.Use(middleware.UserAuth())
	{
		userRoute.GET("/", controller.GetGroupStatus)
		userRoute.POST("/:id/test", controller.RunGroupStatusTest)
		userRoute.POST("/:id/iq-test", controller.RunGroupStatusIQTest)
		userRoute.GET("/:id/iq-test/latest", controller.GetLatestGroupStatusIQTest)
	}
}
