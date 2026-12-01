package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, controller *FeedController) {
	protected := r.Group("/api/v1")
	protected.Use(authMiddleware)
	protected.GET("/feed", controller.List)
	protected.GET("/products/:productID", controller.Get)
}
