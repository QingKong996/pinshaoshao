package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, shipments *ShipmentController, webhook *WebhookHandler) {
	protected := r.Group("/api/v1")
	protected.Use(authMiddleware)
	protected.GET("/shipments", shipments.ListForBuyer)
	protected.GET("/shipments/:shipmentNo", shipments.GetForBuyer)

	r.POST("/api/v1/logistics/webhook", webhook.Handle)
}

func RegisterMerchant(r *gin.Engine, authMiddleware gin.HandlerFunc, shipments *ShipmentController) {
	protected := r.Group("/api/v1/merchant")
	protected.Use(authMiddleware)
	protected.POST("/shipments", shipments.Ship)
	protected.GET("/shipments", shipments.ListForMerchant)
	protected.GET("/shipments/:shipmentNo", shipments.GetForMerchant)
}
