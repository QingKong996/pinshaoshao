package domain

import (
	"math"
	"sort"
	"time"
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

func ValidateStockAdjustment(totalStock int, version int64) error {
	if totalStock < 0 || version < 0 {
		return ErrInvalidInventoryUpdate
	}
	return nil
}

func (i *InventoryItem) AdjustStock(totalStock int, version int64) error {
	if err := ValidateStockAdjustment(totalStock, version); err != nil {
		return err
	}
	if i.Version != version {
		return ErrInventoryVersion
	}
	if totalStock < i.FrozenStock {
		return ErrInventoryBelowFrozen
	}
	i.TotalStock = totalStock
	return nil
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
		return nil, ErrInvalidInventoryUpdate
	}

	quantities := make(map[int]int, len(items))
	for _, item := range items {
		if item.SKUID <= 0 || item.Quantity <= 0 || quantities[item.SKUID] > math.MaxInt-item.Quantity {
			return nil, ErrInvalidInventoryUpdate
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

func (s ReservationStock) EnsureEmpty() error {
	if s.TotalStock > 0 || s.FrozenStock > 0 {
		return ErrInventoryNotEmpty
	}
	return nil
}

func (s *ReservationStock) Freeze(quantity int) error {
	if quantity <= 0 {
		return ErrReservationInvalid
	}
	if s.TotalStock-s.FrozenStock < quantity {
		return ErrInsufficientStock
	}
	s.FrozenStock += quantity
	return nil
}

func (s *ReservationStock) Release(quantity int) error {
	if quantity <= 0 || s.FrozenStock < quantity {
		return ErrReservationInvalid
	}
	s.FrozenStock -= quantity
	return nil
}

func (s *ReservationStock) Commit(quantity int) error {
	if s.TotalStock < quantity {
		return ErrReservationInvalid
	}
	if err := s.Release(quantity); err != nil {
		return err
	}
	s.TotalStock -= quantity
	return nil
}
