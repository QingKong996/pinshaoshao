package application

import (
	"context"
	"errors"
	"time"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/feature/order/domain"
)

type cancellationOrderStore struct {
	repository CancellationRepository
}

type CancellationOrder struct {
	domain.Order
	Items []cancelport.ReservationItem
}

type CancellationRepository interface {
	LockForCancel(ctx context.Context, userID, orderID int) (*CancellationOrder, error)
	LockDueForCancel(ctx context.Context, orderID int, dueBefore time.Time) (*CancellationOrder, error)
	MarkCancelled(ctx context.Context, orderID int) error
	ListDueOrderIDs(ctx context.Context, now time.Time, limit int) ([]int, error)
	ScheduleExpiryRetry(ctx context.Context, orderID int, failedAt time.Time) error
}

func NewCancellationOrderStore(repository CancellationRepository) cancelport.OrderStore {
	return cancellationOrderStore{repository: repository}
}

func (s cancellationOrderStore) LockCancellation(
	ctx context.Context,
	userID int,
	orderID int,
) (*cancelport.CancellationPlan, error) {
	target, err := s.repository.LockForCancel(ctx, userID, orderID)
	if err != nil {
		return nil, mapCancellationOrderError(err)
	}
	return planCancellation(target)
}

func (s cancellationOrderStore) LockExpiry(
	ctx context.Context,
	orderID int,
	now time.Time,
) (*cancelport.CancellationPlan, error) {
	target, err := s.repository.LockDueForCancel(
		ctx,
		orderID,
		now.Add(-domain.PendingPaymentTTL),
	)
	if err != nil {
		return nil, mapCancellationOrderError(err)
	}
	if target == nil {
		return nil, nil
	}
	return planCancellation(target)
}

func (s cancellationOrderStore) MarkCancelled(
	ctx context.Context,
	orderID int,
) error {
	return mapCancellationOrderError(s.repository.MarkCancelled(ctx, orderID))
}

func (s cancellationOrderStore) ListExpiredOrderIDs(
	ctx context.Context,
	now time.Time,
	limit int,
) ([]int, error) {
	return s.repository.ListDueOrderIDs(ctx, now, limit)
}

func (s cancellationOrderStore) ScheduleExpiryRetry(
	ctx context.Context,
	orderID int,
	failedAt time.Time,
) error {
	return s.repository.ScheduleExpiryRetry(ctx, orderID, failedAt)
}

func planCancellation(target *CancellationOrder) (*cancelport.CancellationPlan, error) {
	needsTransition, err := target.Cancel()
	if err != nil {
		return nil, mapCancellationOrderError(err)
	}
	plan := &cancelport.CancellationPlan{OrderID: target.ID, NeedsTransition: needsTransition}
	if needsTransition {
		plan.Items = target.Items
	}
	return plan, nil
}

func mapCancellationOrderError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrOrderNotFound):
		return cancelport.ErrOrderNotFound
	case errors.Is(err, domain.ErrOrderCannotCancel):
		return cancelport.ErrOrderCannotCancel
	case errors.Is(err, domain.ErrOrderStateInvalid):
		return cancelport.ErrOrderStateInvalid
	default:
		return err
	}
}
