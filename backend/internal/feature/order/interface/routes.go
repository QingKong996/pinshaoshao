package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, controller *OrderController, cancellationEnabled bool) {
	protected := r.Group("/api/v1")
	protected.Use(authMiddleware)
	protected.POST("/orders", controller.Create)
	protected.POST("/orders/direct", controller.CreateDirect)
	protected.GET("/orders", controller.List)
	protected.GET("/orders/:orderID", controller.Get)
	if cancellationEnabled {
		protected.POST("/orders/:orderID/cancel", controller.Cancel)
	}
}

func RegisterMerchant(r *gin.Engine, authMiddleware gin.HandlerFunc, controller *OrderController) {
	protected := r.Group("/api/v1/merchant")
	protected.Use(authMiddleware)
	protected.GET("/orders", controller.ListMerchant)
	protected.GET("/orders/:subOrderID", controller.GetMerchant)
	protected.GET("/orders/:subOrderID/receiver", controller.GetMerchantReceiver)
}
