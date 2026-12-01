package repository_test

import (
	"context"
	"errors"
	"testing"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/order/repository"
)

func TestOrderRepositoryRejectsSettlementWithoutTransaction(t *testing.T) {
	orders := repository.NewOrderRepository(nil)
	_, err := orders.LockSettlementTarget(context.Background(), 1)
	if !errors.Is(err, database.ErrTransactionRequired) {
		t.Fatalf("lock settlement target = %v, want transaction required", err)
	}
}
