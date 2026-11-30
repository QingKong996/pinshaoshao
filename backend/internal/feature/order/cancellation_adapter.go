package order

import (
	"context"
	"errors"
	"time"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/feature/order/apperr"
	"pinshaoshao/internal/feature/order/model"
	orderrepository "pinshaoshao/internal/feature/order/repository"
)

type cancellationOrderStore struct {
	repository *orderrepository.OrderRepository
}

func newCancellationOrderStore(repository *orderrepository.OrderRepository) cancellationOrderStore {
	return cancellationOrderStore{repository: repository}
}

func (s cancellationOrderStore) LockForCancel(
	ctx context.Context,
	userID int,
	orderID int,
) (*cancelport.CancelTarget, error) {
	target, err := s.repository.LockForCancel(ctx, userID, orderID)
	if err != nil {
		return nil, mapCancellationOrderError(err)
	}
	return cancellationTarget(target), nil
}

func (s cancellationOrderStore) LockDueForCancel(
	ctx context.Context,
	orderID int,
	now time.Time,
) (*cancelport.CancelTarget, error) {
	target, err := s.repository.LockDueForCancel(
		ctx,
		orderID,
		now.Add(-model.PendingPaymentTTL),
	)
	if err != nil {
		return nil, mapCancellationOrderError(err)
	}
	return cancellationTarget(target), nil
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

func cancellationTarget(target *model.CancelTarget) *cancelport.CancelTarget {
	if target == nil {
		return nil
	}
	items := make([]cancelport.ReservationItem, 0, len(target.Items))
	for _, item := range target.Items {
		items = append(items, cancelport.ReservationItem{
			SKUID:    item.SKUID,
			Quantity: item.Quantity,
		})
	}
	return &cancelport.CancelTarget{
		OrderID: target.OrderID,
		UserID:  target.UserID,
		Status:  cancelport.OrderStatus(target.Status),
		Items:   items,
	}
}

func mapCancellationOrderError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, apperr.ErrOrderNotFound):
		return cancelport.ErrOrderNotFound
	case errors.Is(err, apperr.ErrOrderCannotCancel):
		return cancelport.ErrOrderCannotCancel
	case errors.Is(err, apperr.ErrOrderStateInvalid):
		return cancelport.ErrOrderStateInvalid
	default:
		return err
	}
}

type orderCancellationAdapter struct {
	service CancellationService
}

func (a orderCancellationAdapter) Cancel(
	ctx context.Context,
	userID int,
	orderID int,
) error {
	return mapCancellationServiceError(a.service.Cancel(ctx, userID, orderID))
}

func mapCancellationServiceError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, cancelport.ErrInvalidOrderID):
		return apperr.ErrInvalidOrderID
	case errors.Is(err, cancelport.ErrOrderNotFound):
		return apperr.ErrOrderNotFound
	case errors.Is(err, cancelport.ErrOrderCannotCancel):
		return apperr.ErrOrderCannotCancel
	case errors.Is(err, cancelport.ErrOrderStateInvalid):
		return apperr.ErrOrderStateInvalid
	case errors.Is(err, cancelport.ErrPaymentProviderUnavailable):
		return apperr.ErrPaymentProviderUnavailable
	default:
		return err
	}
}
