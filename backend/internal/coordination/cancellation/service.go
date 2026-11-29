package cancellation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/inventory"
	inventoryapperr "pinshaoshao/internal/feature/inventory/apperr"
	inventorymodel "pinshaoshao/internal/feature/inventory/model"
	orderapperr "pinshaoshao/internal/feature/order/apperr"
	ordermodel "pinshaoshao/internal/feature/order/model"
	"pinshaoshao/internal/feature/order/paymentport"
	"pinshaoshao/internal/outbox"
	"time"
)

type OrderStore interface {
	LockForCancel(ctx context.Context, db database.DBTX, userID int, orderID int) (*ordermodel.CancelTarget, error)
	LockDueForCancel(
		ctx context.Context,
		db database.DBTX,
		orderID int,
		dueBefore time.Time,
	) (*ordermodel.CancelTarget, error)
	MarkCancelled(ctx context.Context, db database.DBTX, orderID int) error
	Load(ctx context.Context, db database.DBTX, userID int, orderID int) (*ordermodel.Order, error)
	ListDueOrderIDs(ctx context.Context, dueBefore time.Time, limit int) ([]int, error)
}

type PaymentCloser interface {
	CloseForOrder(ctx context.Context, db database.DBTX, orderID int, providerConfirmed bool) (*paymentport.CloseResult, error)
}

type PaymentProviderCloser interface {
	CloseProviderForUserOrder(ctx context.Context, userID int, orderID int) (paymentport.ProviderCloseOutcome, error)
	CloseProviderForOrder(ctx context.Context, orderID int) (paymentport.ProviderCloseOutcome, error)
}

type OutboxWriter interface {
	Enqueue(ctx context.Context, db database.DBTX, event outbox.Event) error
}

type Transactor interface {
	WithinTx(ctx context.Context, fn func(context.Context, database.DBTX) error) error
}

type Service struct {
	orderStore     OrderStore
	reservation    inventory.Reservation
	paymentCloser  PaymentCloser
	providerCloser PaymentProviderCloser
	outboxWriter   OutboxWriter
	transactor     Transactor
}

var errRetryCancelWithProviderClose = errors.New("retry order cancel after closing provider payment")

func NewService(
	orderStore OrderStore,
	reservation inventory.Reservation,
	paymentCloser PaymentCloser,
	providerCloser PaymentProviderCloser,
	outboxWriter OutboxWriter,
	transactor Transactor,
) *Service {
	return &Service{
		orderStore:     orderStore,
		reservation:    reservation,
		paymentCloser:  paymentCloser,
		providerCloser: providerCloser,
		outboxWriter:   outboxWriter,
		transactor:     transactor,
	}
}

func (s *Service) Cancel(ctx context.Context, userID int, orderID int) (*ordermodel.Order, error) {
	if orderID <= 0 {
		return nil, fmt.Errorf("service.CancelOrder: %w", orderapperr.ErrInvalidOrderID)
	}

	for attempt := 0; attempt < 2; attempt++ {
		outcome, err := s.providerCloser.CloseProviderForUserOrder(ctx, userID, orderID)
		if err != nil {
			return nil, fmt.Errorf(
				"service.CancelOrder: %w: %v",
				orderapperr.ErrPaymentProviderUnavailable,
				err,
			)
		}
		if outcome == paymentport.ProviderCloseAlreadyPaid {
			return nil, fmt.Errorf("service.CancelOrder: %w", orderapperr.ErrOrderCannotCancel)
		}

		var result *ordermodel.Order
		err = s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
			target, err := s.orderStore.LockForCancel(ctx, db, userID, orderID)
			if err != nil {
				return err
			}
			if target.Status == ordermodel.OrderStatusCancelled {
				if _, err := s.closePayment(ctx, db, target, outcome); err != nil {
					return err
				}
				result, err = s.orderStore.Load(ctx, db, userID, orderID)
				return err
			}
			if target.Status != ordermodel.OrderStatusPendingPayment {
				return orderapperr.ErrOrderCannotCancel
			}
			if _, err := s.cancelTarget(ctx, db, target, outcome); err != nil {
				return err
			}
			result, err = s.orderStore.Load(ctx, db, userID, orderID)
			return err
		})
		if errors.Is(err, errRetryCancelWithProviderClose) && attempt == 0 {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("service.CancelOrder: %w", err)
		}
		return result, nil
	}
	return nil, fmt.Errorf("service.CancelOrder: %w", orderapperr.ErrOrderCannotCancel)
}

func (s *Service) CancelForPayment(ctx context.Context, userID int, orderID int) error {
	_, err := s.Cancel(ctx, userID, orderID)
	return err
}

func (s *Service) CancelForClosedPayment(ctx context.Context, userID int, orderID int) (bool, error) {
	if orderID <= 0 {
		return false, fmt.Errorf(
			"service.CancelOrderForClosedPayment: %w",
			orderapperr.ErrInvalidOrderID,
		)
	}

	changed := false
	err := s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
		target, err := s.orderStore.LockForCancel(ctx, db, userID, orderID)
		if err != nil {
			return err
		}
		if target.Status == ordermodel.OrderStatusCancelled {
			paymentChanged, err := s.closePayment(ctx, db, target, paymentport.ProviderCloseConfirmed)
			if err != nil {
				return err
			}
			changed = paymentChanged
			return nil
		}
		if target.Status != ordermodel.OrderStatusPendingPayment {
			return orderapperr.ErrOrderCannotCancel
		}
		if _, err := s.cancelTarget(ctx, db, target, paymentport.ProviderCloseConfirmed); err != nil {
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
		return orderapperr.ErrInvalidOrderID
	}

	for attempt := 0; attempt < 2; attempt++ {
		dueBefore := time.Now().Add(-ordermodel.PendingPaymentTTL)
		outcome, err := s.providerCloser.CloseProviderForOrder(ctx, orderID)
		if err != nil {
			return fmt.Errorf(
				"service.ExpireOrder: %w: %v",
				orderapperr.ErrPaymentProviderUnavailable,
				err,
			)
		}
		if outcome == paymentport.ProviderCloseAlreadyPaid {
			return nil
		}

		err = s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
			target, err := s.orderStore.LockDueForCancel(ctx, db, orderID, dueBefore)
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
		return orderapperr.ErrInvalidOrderID
	}
	return s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
		target, err := s.orderStore.LockDueForCancel(
			ctx,
			db,
			orderID,
			time.Now().Add(-ordermodel.PendingPaymentTTL),
		)
		if err != nil {
			return err
		}
		if target == nil {
			return nil
		}
		_, err = s.cancelTarget(ctx, db, target, paymentport.ProviderPaymentPendingSettlement)
		return err
	})
}

func (s *Service) DueOrderIDs(ctx context.Context, limit int) ([]int, error) {
	return s.orderStore.ListDueOrderIDs(
		ctx,
		time.Now().Add(-ordermodel.PendingPaymentTTL),
		limit,
	)
}

func (s *Service) cancelTarget(
	ctx context.Context,
	db database.DBTX,
	target *ordermodel.CancelTarget,
	outcome paymentport.ProviderCloseOutcome,
) (bool, error) {
	if len(target.Items) > 0 {
		items := make([]inventorymodel.ReservationItem, 0, len(target.Items))
		for _, item := range target.Items {
			items = append(items, inventorymodel.ReservationItem{
				SKUID:    item.SKUID,
				Quantity: item.Quantity,
			})
		}
		if err := s.reservation.Release(ctx, db, items); err != nil {
			if errors.Is(err, inventoryapperr.ErrReservationInvalid) ||
				errors.Is(err, inventoryapperr.ErrInventoryItemNotFound) {
				return false, orderapperr.ErrOrderStateInvalid
			}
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
	target *ordermodel.CancelTarget,
	outcome paymentport.ProviderCloseOutcome,
) (bool, error) {
	providerConfirmed := outcome == paymentport.ProviderCloseConfirmed
	settlementPending := outcome == paymentport.ProviderPaymentPendingSettlement
	result, err := s.paymentCloser.CloseForOrder(ctx, db, target.OrderID, providerConfirmed)
	if err != nil {
		return false, err
	}
	if result == nil {
		return false, nil
	}
	if result.AlreadySettled {
		if target.Status == ordermodel.OrderStatusCancelled {
			return false, nil
		}
		return false, orderapperr.ErrOrderCannotCancel
	}
	if outcome == paymentport.ProviderCloseNotNeeded &&
		target.Status == ordermodel.OrderStatusPendingPayment &&
		(result.ProviderTransactionID != nil || result.ProviderCreateAttempted) {
		return false, errRetryCancelWithProviderClose
	}
	if providerConfirmed || settlementPending || !result.Closed || result.ProviderTransactionID == nil {
		return result.Transitioned, nil
	}
	if result.PaymentID <= 0 {
		return false, orderapperr.ErrOrderStateInvalid
	}
	payload, err := json.Marshal(struct {
		PaymentNo             string `json:"payment_no"`
		ProviderTransactionID string `json:"provider_transaction_id"`
	}{
		PaymentNo:             result.PaymentNo,
		ProviderTransactionID: *result.ProviderTransactionID,
	})
	if err != nil {
		return false, fmt.Errorf("encode payment close event: %w", err)
	}
	if err := s.outboxWriter.Enqueue(ctx, db, outbox.Event{
		Key:           "payment.close:" + result.PaymentNo,
		Topic:         outbox.TopicPaymentCloseProvider,
		AggregateType: "payment",
		AggregateID:   result.PaymentID,
		Payload:       payload,
	}); err != nil {
		return false, err
	}
	return result.Transitioned, nil
}
