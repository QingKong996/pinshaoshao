// Package mocks provides generated gomock test doubles for product interfaces.
package mocks

//go:generate go tool mockgen -source=../application/product.go -destination=mock_product_repository.go -package=mocks
//go:generate go tool mockgen -source=../application/product_category.go -destination=mock_product_category_repository.go -package=mocks
//go:generate go tool mockgen -source=../application/product_sku.go -destination=mock_product_sku.go -package=mocks
//go:generate go tool mockgen -source=../interface/http_product.go -destination=mock_product_service.go -package=mocks
//go:generate go tool mockgen -source=../interface/http_product_category.go -destination=mock_product_category_service.go -package=mocks
//go:generate go tool mockgen -source=../interface/http_product_sku.go -destination=mock_product_sku_service.go -package=mocks
