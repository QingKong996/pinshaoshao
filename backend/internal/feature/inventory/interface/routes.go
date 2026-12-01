package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, controller *InventoryController) {
	merchant := r.Group("/api/v1/merchant")
	protected := merchant.Group("")
	protected.Use(authMiddleware)
	protected.GET("/inventory", controller.List)
	protected.PATCH("/inventory/:skuID", controller.Update)
}
