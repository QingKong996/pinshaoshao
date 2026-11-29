package paymentport

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pinshaoshao/internal/database"
)

type OrderStatus string

const (
	OrderStatusPendingPayment OrderStatus = "pending_payment"
	OrderStatusPaid           OrderStatus = "paid"
	OrderStatusCancelled      OrderStatus = "cancelled"
)

type Order struct {
	ID               int
	UserID           int
	Status           OrderStatus
	TotalAmountCents int64
	ExpiresAt        time.Time
	Expired          bool
}

var ErrOrderNotFound = errors.New("order not found")

type OrderExpiredError struct {
	OrderID int
}

func (e *OrderExpiredError) Error() string {
	return fmt.Sprintf("order %d expired before payment settlement", e.OrderID)
}

// Lifecycle exposes the order state changes needed by the payment feature.
type Lifecycle interface {
	LockForPayment(ctx context.Context, db database.DBTX, userID int, orderID int) (*Order, error)
	SettlePayment(ctx context.Context, db database.DBTX, orderID int, paidAt time.Time) (OrderStatus, error)
}
