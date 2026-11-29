package model

import (
	"sort"
	"time"

	"pinshaoshao/internal/feature/inventory/apperr"
)

// InventoryItem is an independent stock record enriched with its SKU, product, and category.
type InventoryItem struct {
	SKUID        int
	ProductID    int
	ProductName  string
	CategoryID   *int
	CategoryName *string
	Specs        map[string]string
	PriceCents   int64
	TotalStock   int
	FrozenStock  int
	Version      int64
	IsEnabled    bool
	UpdatedAt    time.Time
}

func (i InventoryItem) AvailableStock() int {
	return i.TotalStock - i.FrozenStock
}

// ReservationItem is a SKU quantity reserved or released by an order.
type ReservationItem struct {
	SKUID    int
	Quantity int
}

type ReservationStock struct {
	SKUID       int
	TotalStock  int
	FrozenStock int
}

func NormalizeReservationItems(items []ReservationItem) ([]ReservationItem, error) {
	if len(items) == 0 {
		return nil, apperr.ErrInvalidInventoryUpdate
	}

	quantities := make(map[int]int, len(items))
	for _, item := range items {
		if item.SKUID <= 0 || item.Quantity <= 0 {
			return nil, apperr.ErrInvalidInventoryUpdate
		}
		quantities[item.SKUID] += item.Quantity
	}

	normalized := make([]ReservationItem, 0, len(quantities))
	for skuID, quantity := range quantities {
		normalized = append(normalized, ReservationItem{
			SKUID:    skuID,
			Quantity: quantity,
		})
	}
	sort.Slice(normalized, func(i, j int) bool {
		return normalized[i].SKUID < normalized[j].SKUID
	})
	return normalized, nil
}

func (s ReservationStock) CanFreeze(quantity int) bool {
	return s.TotalStock-s.FrozenStock >= quantity
}

func (s ReservationStock) CanRelease(quantity int) bool {
	return s.FrozenStock >= quantity
}

func (s ReservationStock) CanCommit(quantity int) bool {
	return s.TotalStock >= quantity && s.FrozenStock >= quantity
}
