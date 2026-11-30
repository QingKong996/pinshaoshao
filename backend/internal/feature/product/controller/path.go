package controller

import (
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

func pathID(ctx *gin.Context, name string) (int, bool) {
	return httpx.PathID(ctx, name)
}
