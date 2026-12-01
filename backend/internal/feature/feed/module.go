package feed

import (
	"pinshaoshao/internal/feature/feed/application"
	"pinshaoshao/internal/feature/feed/infrastructure"
	"pinshaoshao/internal/feature/feed/interface"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	controller *interfaces.FeedController
}

func NewModule(pool *pgxpool.Pool) *Module {
	feedRepository := infrastructure.NewFeedRepository(pool)
	feedService := application.NewFeedService(feedRepository)
	return &Module{
		controller: interfaces.NewFeedController(feedService),
	}
}

func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.controller)
}
