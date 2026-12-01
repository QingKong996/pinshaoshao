package product

import (
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/inventory/application/stockport"
	"pinshaoshao/internal/feature/product/application/catalogport"
	"pinshaoshao/internal/feature/product/infrastructure"
	"pinshaoshao/internal/feature/product/interface"

	"pinshaoshao/internal/feature/product/application"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Module wires the product feature and owns its routes.
type Module struct {
	categoryController *interfaces.ProductCategoryController
	productController  *interfaces.ProductController
	skuController      *interfaces.ProductSKUController
	catalog            catalogport.Catalog
}

// NewModule builds the product feature from its dependencies.
func NewModule(pool *pgxpool.Pool, inventoryLifecycle stockport.Lifecycle) *Module {
	productRepository := infrastructure.NewProductRepository(pool)
	categoryRepository := infrastructure.NewProductCategoryRepository(pool)
	skuRepository := infrastructure.NewProductSKURepository(pool)
	transactor := database.NewTransactor(pool)

	return &Module{
		categoryController: interfaces.NewProductCategoryController(
			application.NewProductCategoryService(categoryRepository),
		),
		productController: interfaces.NewProductController(
			application.NewProductService(productRepository, categoryRepository, inventoryLifecycle, transactor),
		),
		skuController: interfaces.NewProductSKUController(
			application.NewProductSKUService(productRepository, skuRepository, inventoryLifecycle, transactor),
		),
		catalog: skuRepository,
	}
}

// Catalog returns the authoritative SKU snapshot used by checkout.
func (m *Module) Catalog() catalogport.Catalog {
	return m.catalog
}

// Register mounts the product routes on the engine.
func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.categoryController, m.productController, m.skuController)
}
