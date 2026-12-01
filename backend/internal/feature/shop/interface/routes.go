package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, shopController *ShopController, dashboardController *DashboardController) {
	merchant := r.Group("/api/v1/merchant")

	merchant.POST("/login", shopController.Login)
	merchant.POST("/register", shopController.Register)

	protected := merchant.Group("")
	protected.Use(authMiddleware)
	protected.POST("/logout", shopController.Logout)
	protected.GET("/shop", shopController.GetProfile)
	protected.PATCH("/shop", shopController.UpdateProfile)
	protected.GET("/dashboard", dashboardController.Overview)
}
