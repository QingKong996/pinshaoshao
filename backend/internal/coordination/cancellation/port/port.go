package port

import (
	"context"
	"errors"
	"time"

	"pinshaoshao/internal/database"
)

type OrderStatus string

const (
	OrderStatusPendingPayment OrderStatus = "pending_payment"
	OrderStatusCancelled      OrderStatus = "cancelled"
)

var (
	ErrInvalidOrderID             = errors.New("invalid order id")
	ErrOrderNotFound              = errors.New("order not found")
	ErrOrderCannotCancel          = errors.New("order cannot be cancelled")
	ErrOrderStateInvalid          = errors.New("order state is inconsistent")
	ErrPaymentProviderUnavailable = errors.New("payment provider is unavailable")
)

type ReservationItem struct {
	SKUID    int
	Quantity int
}

type CancelTarget struct {
	OrderID int
	UserID  int
	Status  OrderStatus
	Items   []ReservationItem
}

type ProviderCloseOutcome int

const (
	ProviderCloseNotNeeded ProviderCloseOutcome = iota
	ProviderCloseConfirmed
	ProviderCloseAlreadyPaid
	ProviderCloseUnconfirmed
	ProviderPaymentPendingSettlement
)

type CloseMode int

const (
	CloseModeNormal CloseMode = iota
	CloseModeProviderConfirmed
	CloseModeSettlementPending
)

type CloseResult struct {
	Transitioned          bool
	AlreadySettled        bool
	ProviderCloseRequired bool
}

type OrderStore interface {
	LockForCancel(
		ctx context.Context,
		db database.DBTX,
		userID int,
		orderID int,
	) (*CancelTarget, error)
	LockDueForCancel(
		ctx context.Context,
		db database.DBTX,
		orderID int,
		now time.Time,
	) (*CancelTarget, error)
	MarkCancelled(ctx context.Context, db database.DBTX, orderID int) error
	ListExpiredOrderIDs(ctx context.Context, now time.Time, limit int) ([]int, error)
}

type Reservation interface {
	Release(ctx context.Context, db database.DBTX, items []ReservationItem) error
}

type PaymentCloser interface {
	CloseForCancellation(
		ctx context.Context,
		db database.DBTX,
		orderID int,
		mode CloseMode,
	) (*CloseResult, error)
}

type PaymentProviderCloser interface {
	CloseProviderForUserOrder(
		ctx context.Context,
		userID int,
		orderID int,
	) (ProviderCloseOutcome, error)
	CloseProviderForOrder(ctx context.Context, orderID int) (ProviderCloseOutcome, error)
}
