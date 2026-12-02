package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, categoryController *ProductCategoryController, productController *ProductController, skuController *ProductSKUController) {
	merchant := r.Group("/api/v1/merchant")
	protected := merchant.Group("")
	protected.Use(authMiddleware)

	protected.GET("/categories", categoryController.List)
	protected.POST("/categories", categoryController.Create)
	protected.PATCH("/categories/:categoryID", categoryController.Update)
	protected.DELETE("/categories/:categoryID", categoryController.Delete)

	protected.GET("/products", productController.List)
	protected.POST("/products", productController.Create)
	protected.GET("/products/:productID", productController.Get)
	protected.PATCH("/products/:productID", productController.Update)
	protected.PATCH("/products/:productID/status", productController.UpdateStatus)
	protected.DELETE("/products/:productID", productController.Delete)

	protected.GET("/products/:productID/skus", skuController.List)
	protected.POST("/products/:productID/skus", skuController.Create)
	protected.PATCH("/products/:productID/skus/:skuID", skuController.Update)
	protected.DELETE("/products/:productID/skus/:skuID", skuController.Delete)
}
