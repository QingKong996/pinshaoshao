package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, controller *AdminController) {
	group := r.Group("/api/v1/admin")
	group.POST("/login", controller.Login)

	protected := group.Group("")
	protected.Use(authMiddleware)
	protected.POST("/logout", controller.Logout)
	protected.GET("/users", controller.ListUsers)
	protected.PATCH("/users/:userID/status", controller.UpdateUserStatus)
	protected.GET("/shops", controller.ListShops)
	protected.GET("/shops/:shopID", controller.GetShop)
	protected.PATCH("/shops/:shopID/status", controller.UpdateShopStatus)
	protected.GET("/shops/:shopID/categories", controller.ListShopCategories)
	protected.GET("/shops/:shopID/products", controller.ListShopProducts)
	protected.GET("/shops/:shopID/inventory", controller.ListShopInventory)
}
