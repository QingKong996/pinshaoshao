package domain

import (
	"time"
	"unicode/utf8"
)

type ProductStatus string

const (
	ProductStatusOnShelf  ProductStatus = "on_shelf"
	ProductStatusOffShelf ProductStatus = "off_shelf"
)

const maxProductDescriptionLength = 5000

type Product struct {
	ID          int
	ShopID      int
	Name        string
	Description string
	Status      ProductStatus
	CategoryID  *int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func NewProduct(shopID int, name, description string, categoryID *int, status ProductStatus) (*Product, error) {
	if status == "" {
		status = ProductStatusOffShelf
	}
	product := &Product{ShopID: shopID}
	if err := product.Revise(name, description, categoryID, status); err != nil {
		return nil, err
	}
	return product, nil
}

func (p *Product) Revise(name, description string, categoryID *int, status ProductStatus) error {
	if utf8.RuneCountInString(description) > maxProductDescriptionLength {
		return ErrInvalidProductDescription
	}
	p.Name = name
	p.Description = description
	p.CategoryID = categoryID
	p.Status = status
	return nil
}

func (p Product) BelongsTo(shopID int) bool {
	return p.ShopID == shopID
}
