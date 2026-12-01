package domain_test

import (
	"errors"
	"testing"

	"pinshaoshao/internal/feature/inventory/domain"
)

func TestReservationStockTransitions(t *testing.T) {
	stock := domain.ReservationStock{SKUID: 1, TotalStock: 10, FrozenStock: 2}
	if err := stock.Freeze(9); !errors.Is(err, domain.ErrInsufficientStock) || stock.FrozenStock != 2 {
		t.Fatalf("freeze beyond availability: %v, stock = %+v", err, stock)
	}
	if err := stock.Freeze(5); err != nil || stock.FrozenStock != 7 {
		t.Fatalf("freeze: %v, stock = %+v", err, stock)
	}
	if err := stock.Release(2); err != nil || stock.FrozenStock != 5 || stock.TotalStock != 10 {
		t.Fatalf("release: %v, stock = %+v", err, stock)
	}
	if err := stock.Commit(6); !errors.Is(err, domain.ErrReservationInvalid) || stock.FrozenStock != 5 || stock.TotalStock != 10 {
		t.Fatalf("commit beyond reservation: %v, stock = %+v", err, stock)
	}
	if err := stock.Commit(5); err != nil || stock.FrozenStock != 0 || stock.TotalStock != 5 {
		t.Fatalf("commit: %v, stock = %+v", err, stock)
	}
}

func TestInventoryAdjustmentPreservesFrozenStock(t *testing.T) {
	item := domain.InventoryItem{TotalStock: 10, FrozenStock: 4, Version: 8}
	if err := item.AdjustStock(5, 7); !errors.Is(err, domain.ErrInventoryVersion) || item.TotalStock != 10 {
		t.Fatalf("stale adjustment: %v, inventory = %+v", err, item)
	}
	if err := item.AdjustStock(3, 8); !errors.Is(err, domain.ErrInventoryBelowFrozen) || item.TotalStock != 10 {
		t.Fatalf("adjustment below frozen: %v, inventory = %+v", err, item)
	}
	if err := item.AdjustStock(4, 8); err != nil || item.AvailableStock() != 0 {
		t.Fatalf("adjustment to frozen stock: %v, inventory = %+v", err, item)
	}
}
