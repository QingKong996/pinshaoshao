package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, paymentController *PaymentController, webhookHandler *WebhookHandler, opsToken string, opsController *OperationsController) {
	protected := r.Group("/api/v1")
	protected.Use(authMiddleware)
	protected.POST("/payments", paymentController.Create)
	protected.GET("/payments/:paymentNo", paymentController.Get)
	protected.POST("/payments/:paymentNo/pay", paymentController.Pay)
	protected.POST("/payments/:paymentNo/close", paymentController.Close)
	protected.GET("/orders/:orderID/payment", paymentController.GetForOrder)

	r.POST("/api/v1/payment/webhook", webhookHandler.Handle)

	if opsToken != "" {
		internal := r.Group("/internal/payments")
		internal.Use(OpsAuthMiddleware(opsToken))
		internal.GET("/duplicate-refunds/dead", opsController.ListDeadDuplicateRefunds)
		internal.POST("/:paymentNo/reconciliation-retry", opsController.RetryReconciliation)
		internal.POST("/:paymentNo/refund-retry", opsController.RetryRefund)
		internal.POST("/:paymentNo/duplicate-refunds/:eventID/retry", opsController.RetryDuplicateRefund)
	}
}
