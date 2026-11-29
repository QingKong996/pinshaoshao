package model

import (
	"time"

	"pinshaoshao/internal/feature/product/apperr"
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

// ProductSKUUpdate carries the optional fields of a SKU partial update.
// A nil Specs keeps the current specs; a non-nil map replaces them.
type ProductSKUUpdate struct {
	Specs      map[string]string
	PriceCents *int64
	IsEnabled  *bool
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
			return apperr.ErrProductSKUSpecsMismatch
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
