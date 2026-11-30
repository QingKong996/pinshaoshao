package catalogport

import (
	"context"

	"pinshaoshao/internal/database"
)

type SKU struct {
	SKUID       int
	ProductID   int
	ProductName string
	Specs       map[string]string
	PriceCents  int64
	ShopID      int
	ShopName    string
	ShopStatus  string
	Status      string
	Enabled     bool
}

func (s SKU) Available() bool {
	return s.Status == "on_shelf" && s.ShopStatus == "active" && s.Enabled
}

// Catalog exposes the authoritative SKU snapshot used by checkout.
type Catalog interface {
	LockSKUs(
		ctx context.Context,
		db database.DBTX,
		skuIDs []int64,
	) (map[int]SKU, error)
}
