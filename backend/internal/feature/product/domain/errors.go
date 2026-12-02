package domain

import "errors"

var (
	ErrProductNotFound           = errors.New(`product not found`)
	ErrInvalidProductID          = errors.New(`invalid product id`)
	ErrProductSKUAlreadyExists   = errors.New(`product sku with the same specs already exists`)
	ErrProductSKUSpecsMismatch   = errors.New(`product sku specs must have the same keys as the product's existing skus`)
	ErrProductSKUNotFound        = errors.New(`product sku not found`)
	ErrProductSKUHasInventory    = errors.New(`product sku still has inventory`)
	ErrProductHasInventory       = errors.New(`product still has inventory`)
	ErrInvalidProductSKUID       = errors.New(`invalid product sku id`)
	ErrInvalidProductSKUSpecs    = errors.New(`invalid product sku specs`)
	ErrInvalidProductSKUPrice    = errors.New(`invalid product sku price`)
	ErrInvalidProductSKUUpdate   = errors.New(`product sku update must contain at least one field`)
	ErrInvalidProductDescription = errors.New(`product description is too long`)
	ErrInvalidProductName        = errors.New(`invalid product name`)
	ErrInvalidProductStatus      = errors.New(`invalid product status`)
	ErrInvalidCategoryName       = errors.New(`invalid category name`)
	ErrCategoryNotFound          = errors.New(`category not found`)
	ErrCategoryNameTaken         = errors.New(`category name already exists`)
	ErrInvalidCategoryID         = errors.New(`invalid category`)
	ErrInvalidProductListQuery   = errors.New(`invalid product list query`)
	ErrInvalidJsonFormat         = errors.New("invalid json format")
	ErrInternalServer            = errors.New("internal server error")
)
