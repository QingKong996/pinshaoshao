package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/order/paymentport"
	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/model"

	"github.com/google/uuid"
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

type sessionRepository interface {
	CreatePending(
		ctx context.Context,
		db database.DBTX,
		paymentNo string,
		orderID int,
		amountCents int64,
	) (*model.Payment, error)
	GetByOrderForUpdate(ctx context.Context, db database.DBTX, orderID int) (*model.Payment, error)
	GetByPaymentNo(
		ctx context.Context,
		db database.DBTX,
		paymentNo string,
		forUpdate bool,
	) (*model.Payment, error)
	GetForUser(ctx context.Context, userID int, paymentNo string) (*model.Payment, error)
	GetForOrder(ctx context.Context, userID int, orderID int) (*model.Payment, error)
	MarkProviderCreateAttempted(
		ctx context.Context,
		db database.DBTX,
		paymentID int64,
		nextReconciliationAt time.Time,
	) error
	SetProviderTransaction(ctx context.Context, paymentNo string, providerTransactionID string) error
	AttachRefund(ctx context.Context, db database.DBTX, payment *model.Payment) error
}

type settlementRepository interface {
	GetByPaymentNo(
		ctx context.Context,
		db database.DBTX,
		paymentNo string,
		forUpdate bool,
	) (*model.Payment, error)
	SavePaid(ctx context.Context, db database.DBTX, payment *model.Payment) error
	EnsureCancelledRefund(
		ctx context.Context,
		db database.DBTX,
		payment *model.Payment,
	) (*model.Refund, error)
	EnqueueDuplicateRefund(
		ctx context.Context,
		db database.DBTX,
		refund model.DuplicateRefund,
	) error
	PrepareLatePayment(ctx context.Context, paymentNo string, providerTransactionID string) error
	SetProviderTransaction(ctx context.Context, paymentNo string, providerTransactionID string) error
	StopReconciliation(ctx context.Context, paymentNo string, lastError string) error
}

type reconciliationRepository interface {
	ClaimReconciliationForOrder(
		ctx context.Context,
		userID int,
		orderID int,
		lease time.Duration,
	) (*model.ReconciliationTarget, error)
	ClaimDueReconciliation(
		ctx context.Context,
		lease time.Duration,
	) (*model.ReconciliationTarget, error)
	RescheduleReconciliation(
		ctx context.Context,
		paymentNo string,
		nextAt time.Time,
		lastError string,
	) error
	SetProviderTransaction(ctx context.Context, paymentNo string, providerTransactionID string) error
	StopReconciliation(ctx context.Context, paymentNo string, lastError string) error
}

type cancellationRepository interface {
	GetByOrderForUpdate(ctx context.Context, db database.DBTX, orderID int) (*model.Payment, error)
	EnqueueProviderClose(ctx context.Context, paymentNo string, providerTransactionID string) error
	EnqueueProviderCloseTx(
		ctx context.Context,
		db database.DBTX,
		paymentID int64,
		paymentNo string,
		providerTransactionID string,
	) error
	GetProviderCloseTargetForUser(ctx context.Context, userID int, orderID int) (*model.ProviderCloseTarget, error)
	GetProviderCloseTarget(ctx context.Context, orderID int) (*model.ProviderCloseTarget, error)
	SaveClosed(
		ctx context.Context,
		db database.DBTX,
		payment *model.Payment,
		stopReconciliation bool,
	) error
	SetProviderTransaction(ctx context.Context, paymentNo string, providerTransactionID string) error
}

type PaymentRepository interface {
	sessionRepository
	settlementRepository
	reconciliationRepository
	cancellationRepository
}

type PaymentGateway interface {
	CreatePayment(ctx context.Context, input model.ProviderPaymentRequest) (*model.ProviderPaymentResult, error)
	GetPayment(ctx context.Context, providerPaymentNo string) (*model.ProviderPaymentResult, error)
	GetPaymentByMerchantNo(ctx context.Context, merchantOrderNo string) (*model.ProviderPaymentResult, error)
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

type Transactor interface {
	WithinTx(ctx context.Context, fn func(context.Context, database.DBTX) error) error
}

type paymentCore struct {
	gateway        PaymentGateway
	orders         paymentport.Lifecycle
	transactor     Transactor
	orderCanceller OrderCanceller
	orderExpirer   OrderExpirer
	notifyURL      string
	returnURLBase  string
}

type PaymentSessionService struct {
	*paymentCore
	repository   sessionRepository
	settlement   *PaymentSettlementService
	cancellation *PaymentCancellationService
}

type PaymentSettlementService struct {
	*paymentCore
	repository settlementRepository
}

type PaymentReconciliationService struct {
	*paymentCore
	repository reconciliationRepository
	settlement *PaymentSettlementService
}

type PaymentCancellationService struct {
	*paymentCore
	repository cancellationRepository
	settlement *PaymentSettlementService
}

type PaymentService struct {
	*PaymentSessionService
	*PaymentSettlementService
	*PaymentReconciliationService
	*PaymentCancellationService
}

type PaymentSession struct {
	Payment     *model.Payment
	CheckoutURL string
}

func NewPaymentService(
	repository PaymentRepository,
	transactor Transactor,
	config Config,
) *PaymentService {
	core := &paymentCore{
		gateway:        config.Gateway,
		orders:         config.Orders,
		transactor:     transactor,
		orderCanceller: config.OrderCanceller,
		orderExpirer:   config.OrderExpirer,
		notifyURL:      config.NotifyURL,
		returnURLBase:  strings.TrimRight(config.ReturnURLBase, "/"),
	}
	session := &PaymentSessionService{
		paymentCore: core,
		repository:  repository,
	}
	settlement := &PaymentSettlementService{
		paymentCore: core,
		repository:  repository,
	}
	cancellation := &PaymentCancellationService{
		paymentCore: core,
		repository:  repository,
		settlement:  settlement,
	}
	session.cancellation = cancellation
	session.settlement = settlement
	return &PaymentService{
		PaymentSessionService:    session,
		PaymentSettlementService: settlement,
		PaymentReconciliationService: &PaymentReconciliationService{
			paymentCore: core,
			repository:  repository,
			settlement:  settlement,
		},
		PaymentCancellationService: cancellation,
	}
}

func (s *PaymentService) SetOrderLifecycle(lifecycle OrderLifecycle) {
	s.PaymentCancellationService.SetOrderLifecycle(lifecycle)
}

func (s *PaymentCancellationService) SetOrderLifecycle(lifecycle OrderLifecycle) {
	s.paymentCore.orderCanceller = lifecycle
	s.paymentCore.orderExpirer = lifecycle
}

func (s *PaymentSessionService) Create(
	ctx context.Context,
	userID int,
	orderID int,
) (*model.Payment, bool, error) {
	if orderID <= 0 {
		return nil, false, apperr.ErrInvalidOrderID
	}
	if s.orders == nil || s.transactor == nil {
		return nil, false, apperr.ErrInternalServer
	}

	var (
		payment *model.Payment
		created bool
	)
	err := s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
		target, err := s.orders.LockForPayment(ctx, db, userID, orderID)
		if err != nil {
			return mapOrderError(err)
		}
		existing, err := s.repository.GetByOrderForUpdate(ctx, db, orderID)
		if err == nil {
			existing.OrderExpiresAt = target.ExpiresAt
			payment = existing
			return nil
		}
		if !errors.Is(err, apperr.ErrPaymentNotFound) {
			return err
		}
		if target.Expired || target.Status != paymentport.OrderStatusPendingPayment {
			return apperr.ErrOrderNotPayable
		}
		payment, err = s.repository.CreatePending(
			ctx,
			db,
			uuid.NewString(),
			orderID,
			target.TotalAmountCents,
		)
		if err != nil {
			return err
		}
		payment.OrderExpiresAt = target.ExpiresAt
		created = true
		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("service.CreatePayment: %w", err)
	}
	return payment, created, nil
}

func (s *PaymentSessionService) Get(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*model.Payment, error) {
	normalized, err := parsePaymentNo(paymentNo)
	if err != nil {
		return nil, err
	}

	payment, err := s.repository.GetForUser(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.GetPayment: %w", err)
	}
	return payment, nil
}

func (s *PaymentSessionService) GetForOrder(
	ctx context.Context,
	userID int,
	orderID int,
) (*model.Payment, error) {
	if orderID <= 0 {
		return nil, apperr.ErrInvalidOrderID
	}

	payment, err := s.repository.GetForOrder(ctx, userID, orderID)
	if err != nil {
		return nil, fmt.Errorf("service.GetOrderPayment: %w", err)
	}
	return payment, nil
}

func (s *PaymentSessionService) Pay(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*PaymentSession, error) {
	normalized, err := parsePaymentNo(paymentNo)
	if err != nil {
		return nil, err
	}

	payment, err := s.lockPaymentForProvider(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.PayPayment: %w", err)
	}
	if payment.Status == model.PaymentStatusSucceeded {
		return &PaymentSession{Payment: payment}, nil
	}

	if time.Until(payment.OrderExpiresAt) < minProviderPaymentTTL {
		return nil, fmt.Errorf("service.PayPayment: %w", apperr.ErrOrderNotPayable)
	}

	providerExpiresIn := time.Until(payment.OrderExpiresAt)
	result, err := s.gateway.CreatePayment(ctx, model.ProviderPaymentRequest{
		MerchantOrderNo: payment.PaymentNo,
		AmountCents:     payment.AmountCents,
		Currency:        model.CurrencyCNY,
		Subject:         fmt.Sprintf("Order #%d", payment.OrderID),
		NotifyURL:       s.notifyURL,
		ReturnURL:       s.returnURL(payment.OrderID),
		ExpiresIn:       providerExpiresIn,
	})
	if err != nil {
		return nil, fmt.Errorf("service.PayPayment: %w", err)
	}
	if err := validateProviderResult(payment, result); err != nil {
		return nil, fmt.Errorf("service.PayPayment: %w", err)
	}

	switch result.Status {
	case providerPaidStatus:
		settled, err := s.settlement.settleProviderResult(ctx, payment.PaymentNo, result)
		if err != nil {
			return nil, fmt.Errorf("service.PayPayment: %w", err)
		}
		return &PaymentSession{Payment: settled}, nil
	case providerClosedStatus:
		if _, err := s.settlement.handleProviderClosed(
			ctx,
			userID,
			payment.OrderID,
			normalized,
			result.PaymentNo,
		); err != nil {
			return nil, fmt.Errorf("service.PayPayment: %w", err)
		}
		return nil, fmt.Errorf("service.PayPayment: %w", apperr.ErrPaymentClosed)
	}

	if err := s.repository.SetProviderTransaction(ctx, normalized, result.PaymentNo); err != nil {
		if errors.Is(err, apperr.ErrPaymentConflict) ||
			errors.Is(err, apperr.ErrPaymentClosed) {
			s.cancellation.closeOrphanProviderPayment(ctx, normalized, result.PaymentNo)
		}
		return nil, fmt.Errorf("service.PayPayment: %w", err)
	}
	updated, err := s.repository.GetForUser(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.PayPayment: %w", err)
	}
	updated.OrderExpiresAt = payment.OrderExpiresAt
	return &PaymentSession{
		Payment:     updated,
		CheckoutURL: result.CheckoutURL,
	}, nil
}

func (s *PaymentSessionService) lockPaymentForProvider(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*model.Payment, error) {
	if s.orders == nil || s.transactor == nil {
		return nil, apperr.ErrInternalServer
	}

	var result *model.Payment
	err := s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
		payment, err := s.repository.GetByPaymentNo(ctx, db, paymentNo, false)
		if err != nil {
			return err
		}
		target, err := s.orders.LockForPayment(ctx, db, userID, payment.OrderID)
		if err != nil {
			return mapOrderError(err)
		}
		payment, err = s.repository.GetByPaymentNo(ctx, db, paymentNo, true)
		if err != nil {
			return err
		}

		switch payment.Status {
		case model.PaymentStatusSucceeded:
			if err := s.repository.AttachRefund(ctx, db, payment); err != nil {
				return err
			}
			result = payment
			return nil
		case model.PaymentStatusClosed:
			return apperr.ErrPaymentClosed
		}
		switch target.Status {
		case paymentport.OrderStatusPendingPayment:
			if target.Expired {
				return apperr.ErrOrderNotPayable
			}
			payment.OrderExpiresAt = target.ExpiresAt
		case paymentport.OrderStatusPaid:
			return apperr.ErrPaymentConflict
		default:
			return apperr.ErrOrderNotPayable
		}
		if payment.ProviderCreateAttemptedAt == nil {
			if err := s.repository.MarkProviderCreateAttempted(
				ctx,
				db,
				payment.ID,
				time.Now().Add(providerCreateRetryDelay),
			); err != nil {
				return err
			}
		}
		result = payment
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *PaymentSessionService) Close(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*model.Payment, error) {
	normalized, err := parsePaymentNo(paymentNo)
	if err != nil {
		return nil, err
	}

	payment, err := s.repository.GetForUser(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ClosePayment: %w", err)
	}
	if payment.Status == model.PaymentStatusSucceeded {
		return nil, fmt.Errorf("service.ClosePayment: %w", apperr.ErrPaymentConflict)
	}

	if s.orderCanceller == nil {
		return nil, fmt.Errorf("service.ClosePayment: %w", apperr.ErrInternalServer)
	}
	if err := s.orderCanceller.CancelForPayment(ctx, userID, payment.OrderID); err != nil {
		if errors.Is(err, cancelport.ErrOrderCannotCancel) {
			return nil, fmt.Errorf("service.ClosePayment: %w", apperr.ErrPaymentConflict)
		}
		return nil, fmt.Errorf("service.ClosePayment: %w", err)
	}

	closed, err := s.repository.GetForUser(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ClosePayment: %w", err)
	}
	return closed, nil
}

func (s *PaymentCancellationService) CloseForCancellation(
	ctx context.Context,
	db database.DBTX,
	orderID int,
	mode cancelport.CloseMode,
) (*cancelport.CloseResult, error) {
	payment, err := s.repository.GetByOrderForUpdate(ctx, db, orderID)
	if errors.Is(err, apperr.ErrPaymentNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("service.ClosePaymentForOrder: %w", err)
	}

	providerConfirmed := mode == cancelport.CloseModeProviderConfirmed
	settlementPending := mode == cancelport.CloseModeSettlementPending
	result := &cancelport.CloseResult{
		ProviderCloseRequired: payment.ProviderTransactionID != nil ||
			payment.ProviderCreateAttemptedAt != nil,
	}
	stopReconciliation := providerConfirmed ||
		(payment.ProviderTransactionID == nil && payment.ProviderCreateAttemptedAt == nil)
	enqueueProviderClose := func() error {
		if providerConfirmed || settlementPending || payment.ProviderTransactionID == nil {
			return nil
		}
		if err := s.repository.EnqueueProviderCloseTx(
			ctx,
			db,
			payment.ID,
			payment.PaymentNo,
			*payment.ProviderTransactionID,
		); err != nil {
			return fmt.Errorf("service.ClosePaymentForOrder: %w", err)
		}
		return nil
	}

	switch payment.Status {
	case model.PaymentStatusClosed:
		if stopReconciliation {
			if err := s.repository.SaveClosed(
				ctx,
				db,
				payment,
				true,
			); err != nil {
				return nil, fmt.Errorf("service.ClosePaymentForOrder: %w", err)
			}
		}
		if err := enqueueProviderClose(); err != nil {
			return nil, err
		}
		return result, nil
	case model.PaymentStatusSucceeded:
		result.AlreadySettled = true
		return result, nil
	}

	if err := payment.MarkClosed(time.Now()); err != nil {
		return nil, err
	}
	if err := s.repository.SaveClosed(ctx, db, payment, stopReconciliation); err != nil {
		return nil, fmt.Errorf("service.ClosePaymentForOrder: %w", err)
	}
	result.Transitioned = true
	if err := enqueueProviderClose(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *PaymentCancellationService) CloseProviderForUserOrder(
	ctx context.Context,
	userID int,
	orderID int,
) (cancelport.ProviderCloseOutcome, error) {
	target, err := s.repository.GetProviderCloseTargetForUser(ctx, userID, orderID)
	if err != nil {
		return cancelport.ProviderCloseNotNeeded, err
	}
	return s.closeProviderTarget(ctx, target)
}

func (s *PaymentCancellationService) CloseProviderForOrder(
	ctx context.Context,
	orderID int,
) (cancelport.ProviderCloseOutcome, error) {
	target, err := s.repository.GetProviderCloseTarget(ctx, orderID)
	if err != nil {
		return cancelport.ProviderCloseNotNeeded, err
	}
	return s.closeProviderTarget(ctx, target)
}

func (s *PaymentCancellationService) closeProviderTarget(
	ctx context.Context,
	target *model.ProviderCloseTarget,
) (cancelport.ProviderCloseOutcome, error) {
	if target == nil {
		return cancelport.ProviderCloseNotNeeded, nil
	}
	if target.Status == model.PaymentStatusSucceeded {
		return cancelport.ProviderCloseAlreadyPaid, nil
	}
	if target.OrderStatus != string(paymentport.OrderStatusPendingPayment) &&
		target.Status == model.PaymentStatusClosed {
		return cancelport.ProviderCloseNotNeeded, nil
	}
	if target.ProviderTransactionID == nil && target.ProviderCreateAttemptedAt == nil {
		return cancelport.ProviderCloseNotNeeded, nil
	}
	if s.gateway == nil {
		return cancelport.ProviderCloseNotNeeded, apperr.ErrInternalServer
	}

	if target.ProviderTransactionID != nil && strings.TrimSpace(*target.ProviderTransactionID) != "" {
		return s.closeKnownProviderTransaction(ctx, target, strings.TrimSpace(*target.ProviderTransactionID))
	}

	queryCtx, cancel := context.WithTimeout(ctx, reconciliationTimeout)
	result, err := s.gateway.GetPaymentByMerchantNo(queryCtx, target.PaymentNo)
	cancel()
	if err != nil {
		if errors.Is(err, apperr.ErrPaymentProviderNotFound) {
			if target.ProviderCreateAttemptedAt != nil &&
				time.Since(*target.ProviderCreateAttemptedAt) < inFlightCreateGrace {
				return cancelport.ProviderCloseNotNeeded, apperr.ErrPaymentProviderUnavailable
			}
			return cancelport.ProviderCloseUnconfirmed, nil
		}
		return cancelport.ProviderCloseNotNeeded, err
	}
	if err := validateProviderLookupResult(target.PaymentNo, "", target.AmountCents, result); err != nil {
		return cancelport.ProviderCloseNotNeeded, err
	}

	switch result.Status {
	case providerPaidStatus:
		if _, err := s.settlement.settleProviderResult(ctx, target.PaymentNo, result); err != nil {
			return cancelport.ProviderCloseNotNeeded, err
		}
		return cancelport.ProviderCloseAlreadyPaid, nil
	case providerClosedStatus:
		if err := s.repository.SetProviderTransaction(ctx, target.PaymentNo, result.PaymentNo); err != nil {
			return cancelport.ProviderCloseNotNeeded, fmt.Errorf(
				"record closed provider payment: %w",
				err,
			)
		}
		return cancelport.ProviderCloseConfirmed, nil
	case providerPendingStatus:
		if err := s.repository.SetProviderTransaction(ctx, target.PaymentNo, result.PaymentNo); err != nil {
			return cancelport.ProviderCloseNotNeeded, fmt.Errorf(
				"record pending provider payment: %w",
				err,
			)
		}
		return s.closeKnownProviderTransaction(ctx, target, result.PaymentNo)
	default:
		return cancelport.ProviderCloseNotNeeded, apperr.ErrPaymentProviderInvalid
	}
}

func (s *PaymentCancellationService) closeKnownProviderTransaction(
	ctx context.Context,
	target *model.ProviderCloseTarget,
	providerTransactionID string,
) (cancelport.ProviderCloseOutcome, error) {
	closeCtx, cancel := context.WithTimeout(ctx, reconciliationTimeout)
	err := s.gateway.ClosePayment(closeCtx, providerTransactionID)
	cancel()
	switch {
	case err == nil:
		return cancelport.ProviderCloseConfirmed, nil
	case errors.Is(err, apperr.ErrPaymentProviderNotFound):
		return cancelport.ProviderCloseUnconfirmed, nil
	case errors.Is(err, apperr.ErrPaymentConflict):
		queryCtx, queryCancel := context.WithTimeout(ctx, reconciliationTimeout)
		result, queryErr := s.gateway.GetPayment(queryCtx, providerTransactionID)
		queryCancel()
		if queryErr != nil {
			return cancelport.ProviderCloseNotNeeded, queryErr
		}
		if err := validateProviderLookupResult(
			target.PaymentNo,
			providerTransactionID,
			target.AmountCents,
			result,
		); err != nil {
			return cancelport.ProviderCloseNotNeeded, err
		}
		if result.Status == providerClosedStatus {
			return cancelport.ProviderCloseConfirmed, nil
		}
		if result.Status != providerPaidStatus {
			return cancelport.ProviderCloseNotNeeded, apperr.ErrPaymentProviderInvalid
		}
		if _, err := s.settlement.settleProviderResult(ctx, target.PaymentNo, result); err != nil {
			return cancelport.ProviderCloseNotNeeded, err
		}
		return cancelport.ProviderCloseAlreadyPaid, nil
	default:
		return cancelport.ProviderCloseNotNeeded, err
	}
}

func (s *PaymentSettlementService) HandlePaidCallback(
	ctx context.Context,
	request model.PaidCallback,
) (*model.Payment, error) {
	if _, err := parseUUID(request.EventID); err != nil {
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", apperr.ErrInvalidCallback)
	}
	if request.EventType != eventTypePaymentPaid {
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", apperr.ErrInvalidCallback)
	}
	if _, err := parseUUID(request.ProviderTransactionID); err != nil {
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", apperr.ErrInvalidCallback)
	}
	paymentNo, err := parseUUID(request.PaymentNo)
	if err != nil {
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", apperr.ErrInvalidCallback)
	}
	if request.AmountCents <= 0 ||
		strings.ToUpper(strings.TrimSpace(request.Currency)) != model.CurrencyCNY ||
		request.PaidAt.IsZero() {
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", apperr.ErrInvalidCallback)
	}
	request.PaymentNo = paymentNo
	request.ProviderTransactionID = strings.ToLower(strings.TrimSpace(request.ProviderTransactionID))
	request.PaidAt = request.PaidAt.UTC()

	payment, err := s.settlePaid(ctx, request)
	if err != nil {
		if errors.Is(err, apperr.ErrPaymentConflict) {
			slog.ErrorContext(
				ctx,
				"payment callback conflicts with stored payment",
				"alert",
				"payment_callback_conflict",
				"payment_no",
				request.PaymentNo,
				"provider_transaction_id",
				request.ProviderTransactionID,
				"amount_cents",
				request.AmountCents,
				"error",
				err,
			)
		}
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", err)
	}
	if payment.ProviderTransactionID != nil &&
		*payment.ProviderTransactionID != request.ProviderTransactionID {
		slog.ErrorContext(
			ctx,
			"duplicate provider payment scheduled for refund",
			"alert",
			"payment_duplicate_refund_scheduled",
			"payment_no",
			request.PaymentNo,
			"settled_provider_transaction_id",
			*payment.ProviderTransactionID,
			"duplicate_provider_transaction_id",
			request.ProviderTransactionID,
		)
	}
	return payment, nil
}

func (s *PaymentReconciliationService) ReconcileOrder(
	ctx context.Context,
	userID int,
	orderID int,
) (bool, error) {
	if userID <= 0 || orderID <= 0 {
		return false, apperr.ErrInvalidOrderID
	}

	target, err := s.repository.ClaimReconciliationForOrder(
		ctx,
		userID,
		orderID,
		reconciliationLease,
	)
	if err != nil {
		return false, fmt.Errorf("service.ReconcileOrder: %w", err)
	}
	if target == nil {
		return false, nil
	}
	changed, err := s.reconcileTarget(ctx, target)
	if err != nil {
		return changed, fmt.Errorf("service.ReconcileOrder: %w", err)
	}
	return changed, nil
}

func (s *PaymentReconciliationService) ReconcileDue(ctx context.Context, limit int) error {
	var errs []error
	for processed := 0; processed < limit; processed++ {
		if ctx.Err() != nil {
			errs = append(errs, ctx.Err())
			break
		}
		target, err := s.repository.ClaimDueReconciliation(ctx, reconciliationLease)
		if err != nil {
			errs = append(errs, fmt.Errorf("service.ReconcileDue: %w", err))
			break
		}
		if target == nil {
			break
		}
		if _, err := s.reconcileTarget(ctx, target); err != nil {
			errs = append(errs, fmt.Errorf("payment %s: %w", target.PaymentNo, err))
		}
	}
	return errors.Join(errs...)
}

func (s *PaymentReconciliationService) reconcileTarget(
	ctx context.Context,
	target *model.ReconciliationTarget,
) (bool, error) {
	if s.gateway == nil {
		return false, apperr.ErrInternalServer
	}

	queryCtx, cancel := context.WithTimeout(ctx, reconciliationTimeout)
	var (
		result *model.ProviderPaymentResult
		err    error
	)
	if target.ProviderTransactionID != "" {
		result, err = s.gateway.GetPayment(queryCtx, target.ProviderTransactionID)
	} else {
		result, err = s.gateway.GetPaymentByMerchantNo(queryCtx, target.PaymentNo)
	}
	cancel()
	if err != nil {
		if target.ProviderTransactionID == "" && errors.Is(err, apperr.ErrPaymentProviderNotFound) {
			return s.handleUncreatedProviderPayment(ctx, target)
		}
		return false, s.recordReconciliationFailure(ctx, target, err)
	}
	if err := validateProviderLookupResult(
		target.PaymentNo,
		target.ProviderTransactionID,
		target.AmountCents,
		result,
	); err != nil {
		return false, s.recordReconciliationFailure(ctx, target, err)
	}

	switch result.Status {
	case providerPaidStatus:
		if _, err := s.settlement.settleProviderResult(ctx, target.PaymentNo, result); err != nil {
			return false, s.recordReconciliationFailure(ctx, target, err)
		}
		return true, nil
	case providerPendingStatus:
		if target.ProviderTransactionID == "" {
			if err := s.repository.SetProviderTransaction(ctx, target.PaymentNo, result.PaymentNo); err != nil &&
				!errors.Is(err, apperr.ErrPaymentClosed) {
				return false, s.recordReconciliationFailure(ctx, target, err)
			}
		}
		if target.Status == model.PaymentStatusClosed {
			return s.closePendingProviderAfterLocalClose(ctx, target, result.PaymentNo)
		}
		nextAt := time.Now().Add(reconciliationBackoff(target.Attempts))
		if err := s.repository.RescheduleReconciliation(
			ctx,
			target.PaymentNo,
			nextAt,
			"",
		); err != nil {
			return false, err
		}
		return false, nil
	case providerClosedStatus:
		changed, err := s.settlement.handleProviderClosed(
			ctx,
			target.UserID,
			target.OrderID,
			target.PaymentNo,
			result.PaymentNo,
		)
		if err != nil {
			return false, s.recordReconciliationFailure(ctx, target, err)
		}
		return changed, nil
	default:
		return false, s.recordReconciliationFailure(ctx, target, apperr.ErrPaymentProviderInvalid)
	}
}

func (s *PaymentReconciliationService) handleUncreatedProviderPayment(
	ctx context.Context,
	target *model.ReconciliationTarget,
) (bool, error) {
	if target.OrderStatus == string(paymentport.OrderStatusCancelled) &&
		(target.ProviderCreateAttemptedAt == nil ||
			time.Since(*target.ProviderCreateAttemptedAt) >= inFlightCreateGrace) {
		return false, s.recordReconciliationFailure(
			ctx,
			target,
			apperr.ErrPaymentProviderNotFound,
		)
	}
	nextAt := time.Now().Add(reconciliationBackoff(target.Attempts))
	if err := s.repository.RescheduleReconciliation(ctx, target.PaymentNo, nextAt, ""); err != nil {
		return false, err
	}
	return false, nil
}

func (s *PaymentReconciliationService) closePendingProviderAfterLocalClose(
	ctx context.Context,
	target *model.ReconciliationTarget,
	providerTransactionID string,
) (bool, error) {
	closeCtx, cancel := context.WithTimeout(ctx, reconciliationTimeout)
	err := s.gateway.ClosePayment(closeCtx, providerTransactionID)
	cancel()
	switch {
	case err == nil, errors.Is(err, apperr.ErrPaymentProviderNotFound):
		changed, closeErr := s.settlement.handleProviderClosed(
			ctx,
			target.UserID,
			target.OrderID,
			target.PaymentNo,
			providerTransactionID,
		)
		if closeErr != nil {
			return false, s.recordReconciliationFailure(ctx, target, closeErr)
		}
		return changed, nil
	default:
		return false, s.recordReconciliationFailure(ctx, target, err)
	}
}

func (s *PaymentSettlementService) settleProviderResult(
	ctx context.Context,
	paymentNo string,
	result *model.ProviderPaymentResult,
) (*model.Payment, error) {
	settled, err := s.settlePaid(ctx, model.PaidCallback{
		EventID:               uuid.NewString(),
		EventType:             eventTypePaymentPaid,
		ProviderTransactionID: result.PaymentNo,
		PaymentNo:             paymentNo,
		AmountCents:           result.AmountCents,
		Currency:              result.Currency,
		PaidAt:                result.PaidAt,
	})
	if err != nil {
		return nil, err
	}
	if err := s.repository.StopReconciliation(ctx, paymentNo, ""); err != nil {
		return settled, err
	}
	return settled, nil
}

func (s *PaymentSettlementService) handleProviderClosed(
	ctx context.Context,
	userID int,
	orderID int,
	paymentNo string,
	providerTransactionID string,
) (bool, error) {
	if err := s.repository.SetProviderTransaction(
		ctx,
		paymentNo,
		providerTransactionID,
	); err != nil && !errors.Is(err, apperr.ErrPaymentClosed) {
		return false, err
	}
	if s.orderCanceller == nil {
		return false, apperr.ErrInternalServer
	}
	changed, err := s.orderCanceller.CancelForClosedPayment(ctx, userID, orderID)
	if err != nil {
		return false, err
	}
	if err := s.repository.StopReconciliation(ctx, paymentNo, ""); err != nil {
		return changed, err
	}
	return changed, nil
}

func (s *PaymentCancellationService) closeOrphanProviderPayment(
	ctx context.Context,
	paymentNo string,
	providerTransactionID string,
) {
	closeErr := s.gateway.ClosePayment(ctx, providerTransactionID)
	if closeErr == nil || errors.Is(closeErr, apperr.ErrPaymentProviderNotFound) {
		return
	}
	slog.ErrorContext(
		ctx,
		"close provider payment after local conflict",
		"payment_no",
		paymentNo,
		"provider_transaction_id",
		providerTransactionID,
		"error",
		closeErr,
	)
	if errors.Is(closeErr, apperr.ErrPaymentConflict) {
		return
	}
	if enqueueErr := s.repository.EnqueueProviderClose(ctx, paymentNo, providerTransactionID); enqueueErr != nil {
		slog.ErrorContext(
			ctx,
			"enqueue provider close after local conflict",
			"payment_no",
			paymentNo,
			"provider_transaction_id",
			providerTransactionID,
			"error",
			enqueueErr,
		)
	}
}

func (s *PaymentReconciliationService) recordReconciliationFailure(
	ctx context.Context,
	target *model.ReconciliationTarget,
	reconciliationErr error,
) error {
	var recordErr error
	switch {
	case isMissingLocalRecordError(reconciliationErr):
		recordErr = s.repository.StopReconciliation(
			ctx,
			target.PaymentNo,
			reconciliationErr.Error(),
		)
	case !target.CreatedAt.IsZero() && time.Since(target.CreatedAt) >= reconciliationMaxAge:
		slog.ErrorContext(
			ctx,
			"payment reconciliation stopped after max age",
			"alert",
			"payment_reconciliation_stopped",
			"payment_no",
			target.PaymentNo,
			"order_id",
			target.OrderID,
			"attempts",
			target.Attempts,
			"error",
			reconciliationErr,
		)
		recordErr = s.repository.StopReconciliation(
			ctx,
			target.PaymentNo,
			reconciliationErr.Error(),
		)
	default:
		if target.Attempts >= reconciliationAlertThreshold {
			slog.ErrorContext(
				ctx,
				"payment reconciliation failing repeatedly",
				"alert",
				"payment_reconciliation_degraded",
				"payment_no",
				target.PaymentNo,
				"order_id",
				target.OrderID,
				"attempts",
				target.Attempts,
				"error",
				reconciliationErr,
			)
		}
		recordErr = s.repository.RescheduleReconciliation(
			ctx,
			target.PaymentNo,
			time.Now().Add(reconciliationBackoff(target.Attempts)),
			reconciliationErr.Error(),
		)
	}
	if recordErr != nil {
		return errors.Join(
			reconciliationErr,
			fmt.Errorf("record reconciliation failure: %w", recordErr),
		)
	}
	return reconciliationErr
}

func (s *PaymentSettlementService) settlePaid(
	ctx context.Context,
	request model.PaidCallback,
) (*model.Payment, error) {
	payment, err := s.settlePaidOnce(ctx, request)
	if err != nil {
		var expired *paymentport.OrderExpiredError
		if !errors.As(err, &expired) {
			return nil, err
		}
		if s.orderExpirer == nil {
			return nil, apperr.ErrInternalServer
		}
		if err := s.repository.PrepareLatePayment(
			ctx,
			request.PaymentNo,
			request.ProviderTransactionID,
		); err != nil {
			return nil, fmt.Errorf("prepare late payment: %w", err)
		}
		if err := s.orderExpirer.ExpireForLatePayment(ctx, expired.OrderID); err != nil {
			return nil, fmt.Errorf("expire order: %w", err)
		}
		payment, err = s.settlePaidOnce(ctx, request)
	}
	if err != nil {
		return nil, err
	}
	return payment, nil
}

func (s *PaymentSettlementService) settlePaidOnce(
	ctx context.Context,
	request model.PaidCallback,
) (*model.Payment, error) {
	if s.orders == nil || s.transactor == nil {
		return nil, apperr.ErrInternalServer
	}

	var result *model.Payment
	err := s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
		payment, err := s.repository.GetByPaymentNo(ctx, db, request.PaymentNo, false)
		if err != nil {
			return err
		}
		orderID := payment.OrderID
		orderStatus, err := s.orders.SettlePayment(ctx, db, orderID, request.PaidAt)
		if err != nil {
			return mapOrderError(err)
		}

		payment, err = s.repository.GetByPaymentNo(ctx, db, request.PaymentNo, true)
		if err != nil {
			return err
		}
		if payment.OrderID != orderID {
			return apperr.ErrPaymentConflict
		}
		if payment.AmountCents != request.AmountCents {
			return apperr.ErrPaymentConflict
		}
		if payment.Status == model.PaymentStatusSucceeded {
			if payment.ProviderTransactionID == nil {
				return apperr.ErrPaymentConflict
			}
			if *payment.ProviderTransactionID != request.ProviderTransactionID {
				if err := s.repository.EnqueueDuplicateRefund(
					ctx,
					db,
					model.NewDuplicateRefund(payment, request.ProviderTransactionID),
				); err != nil {
					return err
				}
				result = payment
				return nil
			}
		} else {
			if err := payment.MarkSucceeded(
				request.ProviderTransactionID,
				request.PaidAt,
			); err != nil {
				return err
			}
			if err := s.repository.SavePaid(ctx, db, payment); err != nil {
				return err
			}
		}

		if orderStatus == paymentport.OrderStatusCancelled {
			refund, err := s.repository.EnsureCancelledRefund(ctx, db, payment)
			if err != nil {
				return err
			}
			payment.Refund = refund
		}
		result = payment
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *PaymentSessionService) returnURL(orderID int) string {
	if s.returnURLBase == "" {
		return ""
	}
	return fmt.Sprintf("%s/orders/%d", s.returnURLBase, orderID)
}

func parsePaymentNo(value string) (string, error) {
	parsed, err := parseUUID(value)
	if err != nil {
		return "", apperr.ErrInvalidPaymentNo
	}
	return parsed, nil
}

func parseUUID(value string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil {
		return "", err
	}
	if parsed == uuid.Nil {
		return "", errors.New("nil uuid")
	}
	return parsed.String(), nil
}

func validateProviderResult(
	payment *model.Payment,
	result *model.ProviderPaymentResult,
) error {
	if result == nil {
		return apperr.ErrPaymentProviderInvalid
	}
	providerPaymentNo, err := parseUUID(result.PaymentNo)
	status := strings.ToLower(strings.TrimSpace(result.Status))
	if err != nil ||
		strings.TrimSpace(result.MerchantNo) != payment.PaymentNo ||
		result.AmountCents != payment.AmountCents ||
		strings.ToUpper(strings.TrimSpace(result.Currency)) != model.CurrencyCNY {
		return apperr.ErrPaymentProviderInvalid
	}
	switch status {
	case providerPendingStatus:
		if strings.TrimSpace(result.CheckoutURL) == "" {
			return apperr.ErrPaymentProviderInvalid
		}
	case providerPaidStatus:
		if result.PaidAt.IsZero() {
			return apperr.ErrPaymentProviderInvalid
		}
		result.PaidAt = result.PaidAt.UTC()
	case providerClosedStatus:
	default:
		return apperr.ErrPaymentProviderInvalid
	}
	result.PaymentNo = providerPaymentNo
	result.Status = status
	result.Currency = model.CurrencyCNY
	return nil
}

func validateProviderLookupResult(
	paymentNo string,
	expectedProviderTransactionID string,
	amountCents int64,
	result *model.ProviderPaymentResult,
) error {
	if result == nil {
		return apperr.ErrPaymentProviderInvalid
	}
	providerPaymentNo, err := parseUUID(result.PaymentNo)
	if err != nil ||
		(expectedProviderTransactionID != "" && providerPaymentNo != expectedProviderTransactionID) ||
		strings.TrimSpace(result.MerchantNo) != paymentNo ||
		result.AmountCents != amountCents ||
		strings.ToUpper(strings.TrimSpace(result.Currency)) != model.CurrencyCNY {
		return apperr.ErrPaymentProviderInvalid
	}

	result.PaymentNo = providerPaymentNo
	result.Status = strings.ToLower(strings.TrimSpace(result.Status))
	result.Currency = model.CurrencyCNY
	if result.Status != providerPendingStatus &&
		result.Status != providerPaidStatus &&
		result.Status != providerClosedStatus {
		return apperr.ErrPaymentProviderInvalid
	}
	if result.Status == providerPaidStatus && result.PaidAt.IsZero() {
		return apperr.ErrPaymentProviderInvalid
	}
	if result.Status == providerPaidStatus {
		result.PaidAt = result.PaidAt.UTC()
	}
	return nil
}

func reconciliationBackoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	if attempts > reconciliationAlertThreshold {
		return reconciliationSlowWait
	}
	delay := reconciliationBaseWait
	for step := 1; step < attempts; step++ {
		if delay >= reconciliationFastMaxWait {
			return reconciliationFastMaxWait
		}
		delay *= 2
	}
	if delay > reconciliationFastMaxWait {
		return reconciliationFastMaxWait
	}
	return delay
}

func isMissingLocalRecordError(err error) bool {
	return errors.Is(err, apperr.ErrPaymentNotFound) ||
		errors.Is(err, apperr.ErrOrderNotFound)
}

func mapOrderError(err error) error {
	if errors.Is(err, paymentport.ErrOrderNotFound) {
		return apperr.ErrOrderNotFound
	}
	return err
}
