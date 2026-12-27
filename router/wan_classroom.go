package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

func setWanClassroomRouter(r *gin.Engine) {
	g := r.Group("/api/wan", middleware.RouteTag("api"), middleware.GlobalAPIRateLimit(), middleware.UserAuth(), middleware.WanSession, middleware.DecompressRequestMiddleware(), middleware.BodyStorageCleanup())
	g.GET("/keys", middleware.WanKeys)
	g.Use(middleware.WanSelectedKey)
	g.POST("/files", middleware.SystemPerformanceCheck(), middleware.UserCriticalRateLimit("wan_files"), controller.WanUpload)
	g.GET("/tasks", controller.WanHistory)
	g.GET("/videos/:task_id", controller.WanLookup)
	g.GET("/videos/:task_id/content", controller.WanContent)
	g.POST("/videos", middleware.SystemPerformanceCheck(), middleware.WanSubmitOnly, controller.WanIdempotency,
		middleware.RouteTaskPluginEndpoint(), middleware.TaskPluginEndpointOnly(middleware.ModelRequestRateLimit()),
		middleware.PrepareTaskPluginEndpoint(), middleware.Distribute(),
		func(c *gin.Context) { controller.RelayTaskPluginEndpoint(c, controller.RelayTask) })
}
