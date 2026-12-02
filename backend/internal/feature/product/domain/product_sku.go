package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxSKUSpecEntries   = 5
	maxSKUSpecKeyLength = 20
	maxSKUSpecValueLen  = 50
	maxSKUPriceCents    = 1<<53 - 1
)

type ProductSKU struct {
	ID         int
	ProductID  int
	Specs      map[string]string
	PriceCents int64
	IsEnabled  bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func NewProductSKU(productID int, specs map[string]string, priceCents int64, enabled *bool) (*ProductSKU, error) {
	if priceCents < 0 || priceCents > maxSKUPriceCents {
		return nil, ErrInvalidProductSKUPrice
	}
	normalized, err := normalizeSKUSpecs(specs)
	if err != nil {
		return nil, err
	}
	return &ProductSKU{
		ProductID:  productID,
		Specs:      normalized,
		PriceCents: priceCents,
		IsEnabled:  enabled == nil || *enabled,
	}, nil
}

// ProductSKUUpdate carries the optional fields of a SKU partial update.
// A nil Specs keeps the current specs; a non-nil map replaces them.
type ProductSKUUpdate struct {
	Specs      map[string]string
	PriceCents *int64
	IsEnabled  *bool
}

func (u ProductSKUUpdate) Normalize() (ProductSKUUpdate, error) {
	if u.PriceCents != nil && (*u.PriceCents < 0 || *u.PriceCents > maxSKUPriceCents) {
		return ProductSKUUpdate{}, ErrInvalidProductSKUPrice
	}
	if u.Specs == nil {
		if u.PriceCents == nil && u.IsEnabled == nil {
			return ProductSKUUpdate{}, ErrInvalidProductSKUUpdate
		}
		return u, nil
	}
	specs, err := normalizeSKUSpecs(u.Specs)
	if err != nil {
		return ProductSKUUpdate{}, err
	}
	u.Specs = specs
	return u, nil
}

func normalizeSKUSpecs(specs map[string]string) (map[string]string, error) {
	if len(specs) > maxSKUSpecEntries {
		return nil, ErrInvalidProductSKUSpecs
	}
	normalized := make(map[string]string, len(specs))
	for key, value := range specs {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" ||
			utf8.RuneCountInString(key) > maxSKUSpecKeyLength ||
			utf8.RuneCountInString(value) > maxSKUSpecValueLen {
			return nil, ErrInvalidProductSKUSpecs
		}
		if _, exists := normalized[key]; exists {
			return nil, ErrInvalidProductSKUSpecs
		}
		normalized[key] = value
	}
	return normalized, nil
}

func ValidateSKUSpecKeys(
	skus []ProductSKU,
	specs map[string]string,
	ignoreSKUID int,
) error {
	for _, sku := range skus {
		if sku.ID == ignoreSKUID {
			continue
		}
		if !sameSpecKeys(sku.Specs, specs) {
			return ErrProductSKUSpecsMismatch
		}
	}
	return nil
}

func sameSpecKeys(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for name := range a {
		if _, ok := b[name]; !ok {
			return false
		}
	}
	return true
}
