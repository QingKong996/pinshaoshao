package cancellation

import (
	"context"
	"errors"
	"fmt"
	"time"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/transaction"
)

type Service struct {
	orderStore     cancelport.OrderStore
	reservation    cancelport.Reservation
	paymentCloser  cancelport.PaymentCloser
	providerCloser cancelport.PaymentProviderCloser
	txManager      transaction.Runner
}

var errRetryCancelWithProviderClose = errors.New("retry order cancel after closing provider payment")

func NewService(
	orderStore cancelport.OrderStore,
	reservation cancelport.Reservation,
	paymentCloser cancelport.PaymentCloser,
	providerCloser cancelport.PaymentProviderCloser,
	txManager transaction.Runner,
) *Service {
	return &Service{
		orderStore:     orderStore,
		reservation:    reservation,
		paymentCloser:  paymentCloser,
		providerCloser: providerCloser,
		txManager:      txManager,
	}
}

func (s *Service) Cancel(ctx context.Context, userID int, orderID int) error {
	if orderID <= 0 {
		return fmt.Errorf("service.CancelOrder: %w", cancelport.ErrInvalidOrderID)
	}

	for attempt := 0; attempt < 2; attempt++ {
		outcome, err := s.providerCloser.CloseProviderForUserOrder(ctx, userID, orderID)
		if err != nil {
			return fmt.Errorf(
				"service.CancelOrder: %w: %v",
				cancelport.ErrPaymentProviderUnavailable,
				err,
			)
		}
		err = s.txManager.WithinTx(ctx, func(ctx context.Context) error {
			plan, err := s.orderStore.LockCancellation(ctx, userID, orderID)
			if err != nil {
				return err
			}
			if outcome == cancelport.ProviderCloseAlreadyPaid {
				if plan.NeedsTransition {
					return cancelport.ErrOrderCannotCancel
				}
				return nil
			}
			_, err = s.executeCancellation(ctx, plan, outcome)
			return err
		})
		if errors.Is(err, errRetryCancelWithProviderClose) && attempt == 0 {
			continue
		}
		if err != nil {
			return fmt.Errorf("service.CancelOrder: %w", err)
		}
		return nil
	}
	return fmt.Errorf("service.CancelOrder: %w", cancelport.ErrOrderCannotCancel)
}

func (s *Service) CancelForPayment(ctx context.Context, userID int, orderID int) error {
	return s.Cancel(ctx, userID, orderID)
}

func (s *Service) CancelForClosedPayment(ctx context.Context, userID int, orderID int) (bool, error) {
	if orderID <= 0 {
		return false, fmt.Errorf(
			"service.CancelOrderForClosedPayment: %w",
			cancelport.ErrInvalidOrderID,
		)
	}

	changed := false
	err := s.txManager.WithinTx(ctx, func(ctx context.Context) error {
		plan, err := s.orderStore.LockCancellation(ctx, userID, orderID)
		if err != nil {
			return err
		}
		changed, err = s.executeCancellation(
			ctx,
			plan,
			cancelport.ProviderCloseConfirmed,
		)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("service.CancelOrderForClosedPayment: %w", err)
	}
	return changed, nil
}

func (s *Service) Expire(ctx context.Context, orderID int) error {
	if orderID <= 0 {
		return cancelport.ErrInvalidOrderID
	}
	err := s.expire(ctx, orderID)
	if err == nil || ctx.Err() != nil {
		return err
	}
	return errors.Join(err, s.orderStore.ScheduleExpiryRetry(ctx, orderID, time.Now()))
}

func (s *Service) expire(ctx context.Context, orderID int) error {
	for attempt := 0; attempt < 2; attempt++ {
		now := time.Now()
		outcome, err := s.providerCloser.CloseProviderForOrder(ctx, orderID)
		if err != nil {
			return fmt.Errorf(
				"service.ExpireOrder: %w: %v",
				cancelport.ErrPaymentProviderUnavailable,
				err,
			)
		}
		if outcome == cancelport.ProviderCloseAlreadyPaid {
			return nil
		}

		err = s.txManager.WithinTx(ctx, func(ctx context.Context) error {
			plan, err := s.orderStore.LockExpiry(ctx, orderID, now)
			if err != nil {
				return err
			}
			if plan == nil {
				return nil
			}
			_, err = s.executeCancellation(ctx, plan, outcome)
			return err
		})
		if errors.Is(err, errRetryCancelWithProviderClose) && attempt == 0 {
			continue
		}
		return err
	}
	return nil
}

func (s *Service) ExpireForLatePayment(ctx context.Context, orderID int) error {
	if orderID <= 0 {
		return cancelport.ErrInvalidOrderID
	}
	return s.txManager.WithinTx(ctx, func(ctx context.Context) error {
		plan, err := s.orderStore.LockExpiry(
			ctx,
			orderID,
			time.Now(),
		)
		if err != nil {
			return err
		}
		if plan == nil {
			return nil
		}
		_, err = s.executeCancellation(
			ctx,
			plan,
			cancelport.ProviderPaymentPendingSettlement,
		)
		return err
	})
}

func (s *Service) DueOrderIDs(ctx context.Context, limit int) ([]int, error) {
	return s.orderStore.ListExpiredOrderIDs(ctx, time.Now(), limit)
}

func (s *Service) executeCancellation(
	ctx context.Context,
	plan *cancelport.CancellationPlan,
	outcome cancelport.ProviderCloseOutcome,
) (bool, error) {
	if !plan.NeedsTransition {
		return s.closePayment(ctx, plan, outcome)
	}
	if len(plan.Items) > 0 {
		if err := s.reservation.Release(ctx, plan.Items); err != nil {
			return false, err
		}
	}
	if _, err := s.closePayment(ctx, plan, outcome); err != nil {
		return false, err
	}
	if err := s.orderStore.MarkCancelled(ctx, plan.OrderID); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) closePayment(
	ctx context.Context,
	plan *cancelport.CancellationPlan,
	outcome cancelport.ProviderCloseOutcome,
) (bool, error) {
	mode := cancelport.CloseModeNormal
	switch outcome {
	case cancelport.ProviderCloseConfirmed:
		mode = cancelport.CloseModeProviderConfirmed
	case cancelport.ProviderPaymentPendingSettlement:
		mode = cancelport.CloseModeSettlementPending
	}

	result, err := s.paymentCloser.CloseForCancellation(ctx, plan.OrderID, mode)
	if err != nil {
		return false, err
	}
	if result == nil {
		return false, nil
	}
	if result.AlreadySettled {
		if !plan.NeedsTransition {
			return false, nil
		}
		return false, cancelport.ErrOrderCannotCancel
	}
	if outcome == cancelport.ProviderCloseNotNeeded &&
		plan.NeedsTransition &&
		result.ProviderCloseRequired {
		return false, errRetryCancelWithProviderClose
	}
	return result.Transitioned, nil
}
