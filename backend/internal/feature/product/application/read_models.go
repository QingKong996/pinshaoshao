package application

import (
	"pinshaoshao/internal/feature/product/domain"
)

type ProductSort string

const (
	ProductSortCreatedAt ProductSort = "created_at"
	ProductSortUpdatedAt ProductSort = "updated_at"
	ProductSortName      ProductSort = "name"
	ProductSortCategory  ProductSort = "category"
	ProductSortStatus    ProductSort = "status"
	ProductSortSKUCount  ProductSort = "sku_count"
	ProductSortMinPrice  ProductSort = "min_price"
)

type ProductSortOrder string

const (
	ProductSortOrderAsc  ProductSortOrder = "asc"
	ProductSortOrderDesc ProductSortOrder = "desc"
)

// ProductSummary is a product joined with its category and SKU aggregates.
type ProductSummary struct {
	domain.Product
	CategoryName  *string
	SKUCount      int64
	MinPriceCents *int64
	MaxPriceCents *int64
}

type ProductListFilter struct {
	Search        string
	Status        domain.ProductStatus
	CategoryID    *int
	Uncategorized bool
	Sort          ProductSort
	Order         ProductSortOrder
	Page          int
	PageSize      int
}

type ProductListResult struct {
	Products []ProductSummary
	Page     int
	PageSize int
	Total    int64
}
