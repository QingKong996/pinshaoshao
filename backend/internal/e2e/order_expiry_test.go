//go:build integration

package e2e_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"pinshaoshao/internal/coordination/cancellation"
	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/database"
	ordermodule "pinshaoshao/internal/feature/order"
)

func TestOrderExpiryDefersFailedOrderAndProcessesNextBatch(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	userID := insertBuyer(t)
	now := time.Now().UTC()
	insertOrder := func(createdAt time.Time) int {
		t.Helper()
		const query = `INSERT INTO orders
    (user_id, checkout_key, request_hash, receiver_name, receiver_phone, shipping_address, created_at)
VALUES ($1, gen_random_uuid(), repeat('a', 64), 'Receiver', '1234567890', 'Shanghai', $2)
RETURNING id`
		var orderID int
		if err := testPool.QueryRow(ctx, query, userID, createdAt).Scan(&orderID); err != nil {
			t.Fatalf("insert pending order: %v", err)
		}
		return orderID
	}
	failedOrderID := insertOrder(now.Add(-time.Hour))
	nextOrderID := insertOrder(now.Add(-45 * time.Minute))
	insertOrder(now)

	store := ordermodule.NewModule(testPool, nil, nil, nil).CancellationOrderPort()
	closeErr := errors.New("payment close failed")
	payment := expiryPaymentStub{failedOrderID: failedOrderID, err: closeErr}
	service := cancellation.NewService(store, nil, payment, payment, database.NewTransactor(testPool))
	requireDueOrder := func(want int) {
		t.Helper()
		ids, err := service.DueOrderIDs(ctx, 1)
		if err != nil || !slices.Equal(ids, []int{want}) {
			t.Fatalf("due orders = %v, error = %v, want [%d]", ids, err, want)
		}
	}

	requireDueOrder(failedOrderID)
	if err := service.Expire(ctx, failedOrderID); !errors.Is(err, closeErr) {
		t.Fatalf("expire first order: %v, want %v", err, closeErr)
	}
	requireDueOrder(nextOrderID)
	if err := service.Expire(ctx, nextOrderID); err != nil {
		t.Fatalf("expire next order: %v", err)
	}
	if ids, err := service.DueOrderIDs(ctx, 1); err != nil || len(ids) != 0 {
		t.Fatalf("due orders during backoff = %v, error = %v, want none", ids, err)
	}

	var retryAt time.Time
	if err := testPool.QueryRow(ctx, `SELECT expiry_next_attempt_at FROM orders WHERE id = $1`, failedOrderID).Scan(&retryAt); err != nil {
		t.Fatalf("load expiry retry time: %v", err)
	}
	ids, err := store.ListExpiredOrderIDs(ctx, retryAt, 1)
	if err != nil || !slices.Equal(ids, []int{failedOrderID}) {
		t.Fatalf("due orders at retry time = %v, error = %v, want [%d]", ids, err, failedOrderID)
	}
}

type expiryPaymentStub struct {
	cancelport.PaymentProviderCloser
	failedOrderID int
	err           error
}

func (s expiryPaymentStub) CloseProviderForOrder(context.Context, int) (cancelport.ProviderCloseOutcome, error) {
	return cancelport.ProviderCloseNotNeeded, nil
}

func (s expiryPaymentStub) CloseForCancellation(
	_ context.Context,
	orderID int,
	_ cancelport.CloseMode,
) (*cancelport.CloseResult, error) {
	if orderID == s.failedOrderID {
		return nil, s.err
	}
	return nil, nil
}
