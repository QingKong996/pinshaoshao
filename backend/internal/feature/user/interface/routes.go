package interfaces

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine, authMiddleware gin.HandlerFunc, controller *UserController) {
	v1 := r.Group("/api/v1")

	v1.POST("/login", controller.Login)
	v1.POST("/register", controller.Register)

	protected := v1.Group("")
	protected.Use(authMiddleware)
	protected.POST("/logout", controller.Logout)
}
