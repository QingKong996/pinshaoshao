package domain_test

import (
	"testing"

	"pinshaoshao/internal/feature/cart/domain"
)

func TestCartItemAvailability(t *testing.T) {
	onShelf := "on_shelf"
	offShelf := "off_shelf"
	activeShop := "active"
	bannedShop := "banned"
	enabled := true
	disabled := false
	stock := 5

	tests := []struct {
		name string
		item domain.CartItem
		want domain.CartItemAvailability
	}{
		{
			name: "available",
			item: domain.CartItem{
				Quantity:       2,
				ProductStatus:  &onShelf,
				ShopStatus:     &activeShop,
				SKUEnabled:     &enabled,
				AvailableStock: &stock,
			},
			want: domain.CartItemAvailable,
		},
		{
			name: "deleted product",
			item: domain.CartItem{Quantity: 1},
			want: domain.CartItemProductDeleted,
		},
		{
			name: "off shelf product",
			item: domain.CartItem{ProductStatus: &offShelf, ShopStatus: &activeShop, SKUEnabled: &enabled, AvailableStock: &stock},
			want: domain.CartItemProductOffShelf,
		},
		{
			name: "banned shop",
			item: domain.CartItem{ProductStatus: &onShelf, ShopStatus: &bannedShop, SKUEnabled: &enabled, AvailableStock: &stock},
			want: domain.CartItemShopBanned,
		},
		{
			name: "deleted sku",
			item: domain.CartItem{ProductStatus: &onShelf, ShopStatus: &activeShop, AvailableStock: &stock},
			want: domain.CartItemSKUDeleted,
		},
		{
			name: "disabled sku",
			item: domain.CartItem{ProductStatus: &onShelf, ShopStatus: &activeShop, SKUEnabled: &disabled, AvailableStock: &stock},
			want: domain.CartItemSKUDisabled,
		},
		{
			name: "out of stock",
			item: domain.CartItem{Quantity: 1, ProductStatus: &onShelf, ShopStatus: &activeShop, SKUEnabled: &enabled, AvailableStock: intPtr(0)},
			want: domain.CartItemOutOfStock,
		},
		{
			name: "insufficient stock",
			item: domain.CartItem{Quantity: 3, ProductStatus: &onShelf, ShopStatus: &activeShop, SKUEnabled: &enabled, AvailableStock: intPtr(2)},
			want: domain.CartItemInsufficientStock,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.item.Availability(); got != tt.want {
				t.Fatalf("availability = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCatalogSKUAvailableForCart(t *testing.T) {
	available := domain.CatalogSKU{
		ProductStatus:  "on_shelf",
		ShopStatus:     "active",
		Enabled:        true,
		AvailableStock: 1,
	}
	tests := []struct {
		name   string
		mutate func(*domain.CatalogSKU)
		want   bool
	}{
		{name: "available", want: true},
		{name: "off shelf", mutate: func(sku *domain.CatalogSKU) { sku.ProductStatus = "off_shelf" }},
		{name: "shop inactive", mutate: func(sku *domain.CatalogSKU) { sku.ShopStatus = "banned" }},
		{name: "sku disabled", mutate: func(sku *domain.CatalogSKU) { sku.Enabled = false }},
		{name: "out of stock", mutate: func(sku *domain.CatalogSKU) { sku.AvailableStock = 0 }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sku := available
			if tt.mutate != nil {
				tt.mutate(&sku)
			}
			if got := sku.AvailableForCart(); got != tt.want {
				t.Fatalf("available = %v, want %v", got, tt.want)
			}
		})
	}
}

func intPtr(value int) *int {
	return &value
}
