package infrastructure_test

import (
	"context"
	"errors"
	orderinfra "pinshaoshao/internal/feature/order/infrastructure"
	"testing"

	"pinshaoshao/internal/database"
)

func TestOrderRepositoryRejectsSettlementWithoutTransaction(t *testing.T) {
	orders := orderinfra.NewOrderRepository(nil)
	_, err := orders.LockSettlementTarget(context.Background(), 1)
	if !errors.Is(err, database.ErrTransactionRequired) {
		t.Fatalf("lock settlement target = %v, want transaction required", err)
	}
}
