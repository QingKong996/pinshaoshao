package model_test

import (
	"testing"

	"pinshaoshao/internal/feature/cart/model"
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
		item model.CartItem
		want model.CartItemAvailability
	}{
		{
			name: "available",
			item: model.CartItem{
				Quantity:       2,
				ProductStatus:  &onShelf,
				ShopStatus:     &activeShop,
				SKUEnabled:     &enabled,
				AvailableStock: &stock,
			},
			want: model.CartItemAvailable,
		},
		{
			name: "deleted product",
			item: model.CartItem{Quantity: 1},
			want: model.CartItemProductDeleted,
		},
		{
			name: "off shelf product",
			item: model.CartItem{ProductStatus: &offShelf, ShopStatus: &activeShop, SKUEnabled: &enabled, AvailableStock: &stock},
			want: model.CartItemProductOffShelf,
		},
		{
			name: "banned shop",
			item: model.CartItem{ProductStatus: &onShelf, ShopStatus: &bannedShop, SKUEnabled: &enabled, AvailableStock: &stock},
			want: model.CartItemShopBanned,
		},
		{
			name: "deleted sku",
			item: model.CartItem{ProductStatus: &onShelf, ShopStatus: &activeShop, AvailableStock: &stock},
			want: model.CartItemSKUDeleted,
		},
		{
			name: "disabled sku",
			item: model.CartItem{ProductStatus: &onShelf, ShopStatus: &activeShop, SKUEnabled: &disabled, AvailableStock: &stock},
			want: model.CartItemSKUDisabled,
		},
		{
			name: "out of stock",
			item: model.CartItem{Quantity: 1, ProductStatus: &onShelf, ShopStatus: &activeShop, SKUEnabled: &enabled, AvailableStock: intPtr(0)},
			want: model.CartItemOutOfStock,
		},
		{
			name: "insufficient stock",
			item: model.CartItem{Quantity: 3, ProductStatus: &onShelf, ShopStatus: &activeShop, SKUEnabled: &enabled, AvailableStock: intPtr(2)},
			want: model.CartItemInsufficientStock,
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
	available := model.CatalogSKU{
		ProductStatus:  "on_shelf",
		ShopStatus:     "active",
		Enabled:        true,
		AvailableStock: 1,
	}
	tests := []struct {
		name   string
		mutate func(*model.CatalogSKU)
		want   bool
	}{
		{name: "available", want: true},
		{name: "off shelf", mutate: func(sku *model.CatalogSKU) { sku.ProductStatus = "off_shelf" }},
		{name: "shop inactive", mutate: func(sku *model.CatalogSKU) { sku.ShopStatus = "banned" }},
		{name: "sku disabled", mutate: func(sku *model.CatalogSKU) { sku.Enabled = false }},
		{name: "out of stock", mutate: func(sku *model.CatalogSKU) { sku.AvailableStock = 0 }},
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
