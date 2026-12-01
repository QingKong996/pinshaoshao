package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, controller *AddressController) {
	protected := r.Group("/api/v1")
	protected.Use(authMiddleware)
	protected.GET("/addresses", controller.List)
	protected.POST("/addresses", controller.Create)
	protected.PUT("/addresses/:addressID", controller.Update)
	protected.DELETE("/addresses/:addressID", controller.Delete)
	protected.POST("/addresses/:addressID/default", controller.SetDefault)
}
