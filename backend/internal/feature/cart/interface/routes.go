package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, controller *CartController) {
	protected := r.Group("/api/v1")
	protected.Use(authMiddleware)
	protected.GET("/cart", controller.List)
	protected.POST("/cart/items", controller.Add)
	protected.PATCH("/cart/items/:itemID", controller.UpdateQuantity)
	protected.DELETE("/cart/items/:itemID", controller.Delete)
}
