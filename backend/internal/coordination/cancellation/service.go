package cancellation

import (
	"context"
	"errors"
	"fmt"
	"time"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/database"
)

type Transactor interface {
	WithinTx(ctx context.Context, fn func(context.Context, database.DBTX) error) error
}

type Service struct {
	orderStore     cancelport.OrderStore
	reservation    cancelport.Reservation
	paymentCloser  cancelport.PaymentCloser
	providerCloser cancelport.PaymentProviderCloser
	transactor     Transactor
}

var errRetryCancelWithProviderClose = errors.New("retry order cancel after closing provider payment")

func NewService(
	orderStore cancelport.OrderStore,
	reservation cancelport.Reservation,
	paymentCloser cancelport.PaymentCloser,
	providerCloser cancelport.PaymentProviderCloser,
	transactor Transactor,
) *Service {
	return &Service{
		orderStore:     orderStore,
		reservation:    reservation,
		paymentCloser:  paymentCloser,
		providerCloser: providerCloser,
		transactor:     transactor,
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
		if outcome == cancelport.ProviderCloseAlreadyPaid {
			return fmt.Errorf("service.CancelOrder: %w", cancelport.ErrOrderCannotCancel)
		}

		err = s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
			target, err := s.orderStore.LockForCancel(ctx, db, userID, orderID)
			if err != nil {
				return err
			}
			if target.Status == cancelport.OrderStatusCancelled {
				_, err := s.closePayment(ctx, db, target, outcome)
				return err
			}
			if target.Status != cancelport.OrderStatusPendingPayment {
				return cancelport.ErrOrderCannotCancel
			}
			if _, err := s.cancelTarget(ctx, db, target, outcome); err != nil {
				return err
			}
			return nil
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
	err := s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
		target, err := s.orderStore.LockForCancel(ctx, db, userID, orderID)
		if err != nil {
			return err
		}
		if target.Status == cancelport.OrderStatusCancelled {
			paymentChanged, err := s.closePayment(
				ctx,
				db,
				target,
				cancelport.ProviderCloseConfirmed,
			)
			if err != nil {
				return err
			}
			changed = paymentChanged
			return nil
		}
		if target.Status != cancelport.OrderStatusPendingPayment {
			return cancelport.ErrOrderCannotCancel
		}
		if _, err := s.cancelTarget(
			ctx,
			db,
			target,
			cancelport.ProviderCloseConfirmed,
		); err != nil {
			return err
		}
		changed = true
		return nil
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

		err = s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
			target, err := s.orderStore.LockDueForCancel(ctx, db, orderID, now)
			if err != nil {
				return err
			}
			if target == nil {
				return nil
			}
			_, err = s.cancelTarget(ctx, db, target, outcome)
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
	return s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
		target, err := s.orderStore.LockDueForCancel(
			ctx,
			db,
			orderID,
			time.Now(),
		)
		if err != nil {
			return err
		}
		if target == nil {
			return nil
		}
		_, err = s.cancelTarget(
			ctx,
			db,
			target,
			cancelport.ProviderPaymentPendingSettlement,
		)
		return err
	})
}

func (s *Service) DueOrderIDs(ctx context.Context, limit int) ([]int, error) {
	return s.orderStore.ListExpiredOrderIDs(ctx, time.Now(), limit)
}

func (s *Service) cancelTarget(
	ctx context.Context,
	db database.DBTX,
	target *cancelport.CancelTarget,
	outcome cancelport.ProviderCloseOutcome,
) (bool, error) {
	if len(target.Items) > 0 {
		if err := s.reservation.Release(ctx, db, target.Items); err != nil {
			return false, err
		}
	}
	paymentChanged, err := s.closePayment(ctx, db, target, outcome)
	if err != nil {
		return false, err
	}
	if err := s.orderStore.MarkCancelled(ctx, db, target.OrderID); err != nil {
		return false, err
	}
	return paymentChanged, nil
}

func (s *Service) closePayment(
	ctx context.Context,
	db database.DBTX,
	target *cancelport.CancelTarget,
	outcome cancelport.ProviderCloseOutcome,
) (bool, error) {
	mode := cancelport.CloseModeNormal
	switch outcome {
	case cancelport.ProviderCloseConfirmed:
		mode = cancelport.CloseModeProviderConfirmed
	case cancelport.ProviderPaymentPendingSettlement:
		mode = cancelport.CloseModeSettlementPending
	}

	result, err := s.paymentCloser.CloseForCancellation(ctx, db, target.OrderID, mode)
	if err != nil {
		return false, err
	}
	if result == nil {
		return false, nil
	}
	if result.AlreadySettled {
		if target.Status == cancelport.OrderStatusCancelled {
			return false, nil
		}
		return false, cancelport.ErrOrderCannotCancel
	}
	if outcome == cancelport.ProviderCloseNotNeeded &&
		target.Status == cancelport.OrderStatusPendingPayment &&
		result.ProviderCloseRequired {
		return false, errRetryCancelWithProviderClose
	}
	return result.Transitioned, nil
}
