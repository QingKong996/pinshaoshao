package domain

import (
	"strings"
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
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return ErrInvalidProductName
	}
	if utf8.RuneCountInString(description) > maxProductDescriptionLength {
		return ErrInvalidProductDescription
	}
	if err := p.ChangeStatus(status); err != nil {
		return err
	}
	p.Name = name
	p.Description = description
	p.CategoryID = categoryID
	return nil
}

func (product *Product) ChangeStatus(status ProductStatus) error {
	if status != ProductStatusOnShelf && status != ProductStatusOffShelf {
		return ErrInvalidProductStatus
	}
	product.Status = status
	return nil
}

func (p Product) BelongsTo(shopID int) bool {
	return p.ShopID == shopID
}
