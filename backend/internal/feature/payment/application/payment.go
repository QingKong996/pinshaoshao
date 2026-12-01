package application

import (
	"context"
	"strings"
	"time"

	"pinshaoshao/internal/feature/order/application/paymentport"
	"pinshaoshao/internal/feature/payment/domain"
	"pinshaoshao/internal/transaction"
)

const (
	eventTypePaymentPaid         = "payment.paid"
	providerPendingStatus        = "pending"
	providerPaidStatus           = "paid"
	providerClosedStatus         = "closed"
	minProviderPaymentTTL        = 60 * time.Second
	inFlightCreateGrace          = 15 * time.Second
	reconciliationLease          = 2 * time.Minute
	reconciliationTimeout        = 3 * time.Second
	reconciliationBaseWait       = 30 * time.Second
	reconciliationFastMaxWait    = 5 * time.Minute
	reconciliationSlowWait       = 30 * time.Minute
	reconciliationAlertThreshold = 5
	reconciliationMaxAge         = 7 * 24 * time.Hour
	providerCreateRetryDelay     = 30 * time.Second
)

type PaymentRepository interface {
	CreatePending(ctx context.Context, paymentNo string, orderID int, amountCents int64) (*domain.Payment, error)
	GetByOrderForUpdate(ctx context.Context, orderID int) (*domain.Payment, error)
	GetByPaymentNo(ctx context.Context, paymentNo string, forUpdate bool) (*domain.Payment, error)
	GetForUser(ctx context.Context, userID int, paymentNo string) (*domain.Payment, error)
	GetForOrder(ctx context.Context, userID int, orderID int) (*domain.Payment, error)
	MarkProviderCreateAttempted(ctx context.Context, paymentID int64, nextReconciliationAt time.Time) error
	SetProviderTransaction(ctx context.Context, paymentNo string, providerTransactionID string) error
	AttachRefund(ctx context.Context, payment *domain.Payment) error

	SavePaid(ctx context.Context, payment *domain.Payment) error
	EnsureCancelledRefund(ctx context.Context, payment *domain.Payment) (*domain.Refund, error)
	EnqueueDuplicateRefund(ctx context.Context, refund domain.DuplicateRefund) error
	PrepareLatePayment(ctx context.Context, paymentNo string, providerTransactionID string) error

	ClaimReconciliationForOrder(ctx context.Context, userID int, orderID int, lease time.Duration) (*ReconciliationTarget, error)
	ClaimDueReconciliation(ctx context.Context, lease time.Duration) (*ReconciliationTarget, error)
	RescheduleReconciliation(ctx context.Context, paymentNo string, nextAt time.Time, lastError string) error
	StopReconciliation(ctx context.Context, paymentNo string, lastError string) error

	EnqueueProviderClose(ctx context.Context, paymentNo string, providerTransactionID string) error
	EnqueueProviderCloseByID(ctx context.Context, paymentID int64, paymentNo string, providerTransactionID string) error
	GetProviderCloseTargetForUser(ctx context.Context, userID int, orderID int) (*ProviderCloseTarget, error)
	GetProviderCloseTarget(ctx context.Context, orderID int) (*ProviderCloseTarget, error)
	SaveClosed(ctx context.Context, payment *domain.Payment, stopReconciliation bool) error
}

type PaymentGateway interface {
	CreatePayment(ctx context.Context, input ProviderPaymentRequest) (*ProviderPaymentResult, error)
	GetPayment(ctx context.Context, providerPaymentNo string) (*ProviderPaymentResult, error)
	GetPaymentByMerchantNo(ctx context.Context, merchantOrderNo string) (*ProviderPaymentResult, error)
	ClosePayment(ctx context.Context, providerPaymentNo string) error
}

type OrderCanceller interface {
	CancelForPayment(ctx context.Context, userID int, orderID int) error
	CancelForClosedPayment(ctx context.Context, userID int, orderID int) (bool, error)
}

type OrderExpirer interface {
	ExpireForLatePayment(ctx context.Context, orderID int) error
}

type OrderLifecycle interface {
	OrderCanceller
	OrderExpirer
}

type Config struct {
	NotifyURL      string
	ReturnURLBase  string
	Gateway        PaymentGateway
	Orders         paymentport.Lifecycle
	OrderCanceller OrderCanceller
	OrderExpirer   OrderExpirer
}

type PaymentSession struct {
	Payment     *domain.Payment
	CheckoutURL string
}

type PaymentService struct {
	repository     PaymentRepository
	txManager      transaction.Runner
	gateway        PaymentGateway
	orders         paymentport.Lifecycle
	orderCanceller OrderCanceller
	orderExpirer   OrderExpirer
	notifyURL      string
	returnURLBase  string
}

func NewPaymentService(
	repository PaymentRepository,
	txManager transaction.Runner,
	config Config,
) *PaymentService {
	return &PaymentService{
		repository:     repository,
		txManager:      txManager,
		gateway:        config.Gateway,
		orders:         config.Orders,
		orderCanceller: config.OrderCanceller,
		orderExpirer:   config.OrderExpirer,
		notifyURL:      config.NotifyURL,
		returnURLBase:  strings.TrimRight(config.ReturnURLBase, "/"),
	}
}

func (s *PaymentService) SetOrderLifecycle(lifecycle OrderLifecycle) {
	s.orderCanceller = lifecycle
	s.orderExpirer = lifecycle
}
