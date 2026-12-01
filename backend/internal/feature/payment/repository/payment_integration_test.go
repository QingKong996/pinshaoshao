//go:build integration

package repository_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/model"
	paymentrepository "pinshaoshao/internal/feature/payment/repository"
	"pinshaoshao/internal/outbox"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()

	container, err := postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("pinshaoshao_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Fatalf("start postgres container: %v", err)
	}

	dsn := container.MustConnectionString(ctx, "sslmode=disable")
	if err := migrate(ctx, dsn); err != nil {
		log.Fatalf("migrate test database: %v", err)
	}

	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("connect test database: %v", err)
	}

	code := m.Run()

	testPool.Close()
	if err := testcontainers.TerminateContainer(container); err != nil {
		log.Printf("terminate postgres container: %v", err)
	}
	os.Exit(code)
}

func migrate(ctx context.Context, dsn string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	goose.SetLogger(goose.NopLogger())
	return goose.UpContext(ctx, db, filepath.Join("..", "..", "..", "..", "migrations"))
}

func TestPaymentRepositoryPersistsProviderState(t *testing.T) {
	resetPaymentDatabase(t)
	ctx := context.Background()
	userID := insertUser(t, "buyer01")
	orderID := insertOrder(t, userID, 3998)
	repository := newPaymentRepository()

	paymentNo := uuid.NewString()
	payment, err := repository.CreatePending(ctx, paymentNo, orderID, 3998)
	if err != nil {
		t.Fatalf("create pending payment: %v", err)
	}
	if payment.Status != model.PaymentStatusPending ||
		payment.OrderID != orderID ||
		payment.AmountCents != 3998 {
		t.Fatalf("payment = %+v", payment)
	}

	if _, err := repository.GetForUser(ctx, userID, paymentNo); err != nil {
		t.Fatalf("get payment for user: %v", err)
	}
	otherUserID := insertUser(t, "buyer02")
	if _, err := repository.GetForUser(ctx, otherUserID, paymentNo); !errors.Is(err, apperr.ErrPaymentNotFound) {
		t.Fatalf("other user error = %v, want %v", err, apperr.ErrPaymentNotFound)
	}

	nextReconciliationAt := time.Now().UTC().Add(30 * time.Second)
	if err := repository.MarkProviderCreateAttempted(
		ctx,
		payment.ID,
		nextReconciliationAt,
	); err != nil {
		t.Fatalf("mark provider create attempted: %v", err)
	}

	providerTransactionID := uuid.NewString()
	if err := repository.SetProviderTransaction(
		ctx,
		paymentNo,
		providerTransactionID,
	); err != nil {
		t.Fatalf("set provider transaction: %v", err)
	}

	stored, err := repository.GetByPaymentNo(ctx, paymentNo, false)
	if err != nil {
		t.Fatalf("get stored payment: %v", err)
	}
	if stored.ProviderCreateAttemptedAt == nil ||
		stored.ProviderTransactionID == nil ||
		*stored.ProviderTransactionID != providerTransactionID {
		t.Fatalf("stored payment = %+v", stored)
	}

	paidAt := time.Now().UTC().Truncate(time.Microsecond)
	if err := stored.MarkSucceeded(providerTransactionID, paidAt); err != nil {
		t.Fatalf("mark payment succeeded: %v", err)
	}
	if err := repository.SavePaid(ctx, stored); err != nil {
		t.Fatalf("save paid payment: %v", err)
	}
	paid, err := repository.GetByPaymentNo(ctx, paymentNo, false)
	if err != nil {
		t.Fatalf("get paid payment: %v", err)
	}
	if paid.Status != model.PaymentStatusSucceeded ||
		paid.PaidAt == nil ||
		!paid.PaidAt.Equal(paidAt) {
		t.Fatalf("paid payment = %+v", paid)
	}
}

func TestPaymentRepositoryPersistsClosedReconciliation(t *testing.T) {
	resetPaymentDatabase(t)
	ctx := context.Background()
	userID := insertUser(t, "buyer01")
	orderID := insertOrder(t, userID, 3998)
	repository := newPaymentRepository()

	payment, err := repository.CreatePending(ctx, uuid.NewString(), orderID, 3998)
	if err != nil {
		t.Fatalf("create pending payment: %v", err)
	}
	if err := repository.SaveClosed(ctx, &model.Payment{
		ID:        payment.ID,
		UpdatedAt: time.Now().UTC(),
	}, true); err != nil {
		t.Fatalf("save closed payment: %v", err)
	}
	closed, err := repository.GetForOrder(ctx, userID, orderID)
	if err != nil || closed.AwaitingProviderResult {
		t.Fatalf("closed payment without provider attempt = %+v/%v", closed, err)
	}

	providerTransactionID := uuid.NewString()
	if err := repository.PrepareLatePayment(
		ctx,
		payment.PaymentNo,
		providerTransactionID,
	); err != nil {
		t.Fatalf("prepare late payment: %v", err)
	}
	awaiting, err := repository.GetForOrder(ctx, userID, orderID)
	if err != nil || !awaiting.AwaitingProviderResult || awaiting.Refund != nil {
		t.Fatalf("payment awaiting late settlement = %+v/%v", awaiting, err)
	}
	if err := repository.RescheduleReconciliation(
		ctx,
		payment.PaymentNo,
		databasePast(t),
		"",
	); err != nil {
		t.Fatalf("reschedule reconciliation: %v", err)
	}

	target, err := repository.ClaimReconciliationForOrder(
		ctx,
		userID,
		orderID,
		time.Minute,
	)
	if err != nil {
		t.Fatalf("claim reconciliation: %v", err)
	}
	if target == nil ||
		target.PaymentNo != payment.PaymentNo ||
		target.ProviderTransactionID != providerTransactionID ||
		target.Status != model.PaymentStatusClosed ||
		target.Attempts != 1 {
		t.Fatalf("reconciliation target = %+v", target)
	}
}

func TestPaymentRepositoryStoppedReconciliationIsNotAwaitingProviderResult(t *testing.T) {
	resetPaymentDatabase(t)
	ctx := context.Background()
	userID := insertUser(t, "buyer01")
	orderID := insertOrder(t, userID, 3998)
	repository := newPaymentRepository()

	payment, err := repository.CreatePending(ctx, uuid.NewString(), orderID, 3998)
	if err != nil {
		t.Fatalf("create pending payment: %v", err)
	}
	if err := repository.SetProviderTransaction(
		ctx,
		payment.PaymentNo,
		uuid.NewString(),
	); err != nil {
		t.Fatalf("set provider transaction: %v", err)
	}
	if err := repository.StopReconciliation(
		ctx,
		payment.PaymentNo,
		apperr.ErrPaymentProviderUnavailable.Error(),
	); err != nil {
		t.Fatalf("stop reconciliation: %v", err)
	}

	stopped, err := repository.GetForOrder(ctx, userID, orderID)
	if err != nil {
		t.Fatalf("get stopped payment: %v", err)
	}
	if stopped.AwaitingProviderResult {
		t.Fatal("stopped reconciliation must not be awaiting provider result")
	}

	if err := repository.ResumeReconciliation(ctx, payment.PaymentNo); err != nil {
		t.Fatalf("resume reconciliation: %v", err)
	}
	resumed, err := repository.GetForOrder(ctx, userID, orderID)
	if err != nil {
		t.Fatalf("get resumed payment: %v", err)
	}
	if !resumed.AwaitingProviderResult {
		t.Fatal("resumed reconciliation must be awaiting provider result")
	}

	target, err := repository.ClaimDueReconciliation(ctx, time.Minute)
	if err != nil {
		t.Fatalf("claim resumed reconciliation: %v", err)
	}
	if target == nil || !target.ManualRetry || target.Attempts != 1 {
		t.Fatalf("resumed reconciliation target = %+v", target)
	}
}

func TestRefundRepositoryClaimsReschedulesAndRetries(t *testing.T) {
	resetPaymentDatabase(t)
	ctx := context.Background()
	userID := insertUser(t, "buyer01")
	orderID := insertOrder(t, userID, 3998)
	repository := newPaymentRepository()
	refundRepository := paymentrepository.NewRefundRepository(testPool)

	payment, err := repository.CreatePending(ctx, uuid.NewString(), orderID, 3998)
	if err != nil {
		t.Fatalf("create pending payment: %v", err)
	}
	refund, err := repository.EnsureCancelledRefund(ctx, payment)
	if err != nil {
		t.Fatalf("ensure cancelled refund: %v", err)
	}
	if refund.Status != model.RefundStatusPending || refund.AmountCents != 3998 {
		t.Fatalf("refund = %+v", refund)
	}

	claimed, err := refundRepository.ClaimDue(ctx, time.Minute)
	if err != nil {
		t.Fatalf("claim due refund: %v", err)
	}
	if claimed == nil || claimed.RefundNo != refund.RefundNo || claimed.Attempts != 1 {
		t.Fatalf("claimed refund = %+v", claimed)
	}
	if err := refundRepository.Reschedule(
		ctx,
		claimed.RefundNo,
		databasePast(t),
		"temporary error",
	); err != nil {
		t.Fatalf("reschedule refund: %v", err)
	}
	claimedAgain, err := refundRepository.ClaimDue(ctx, time.Minute)
	if err != nil {
		t.Fatalf("claim rescheduled refund: %v", err)
	}
	if claimedAgain == nil || claimedAgain.Attempts != 2 {
		t.Fatalf("claimed again = %+v", claimedAgain)
	}
	if err := refundRepository.MarkFailed(ctx, claimedAgain.RefundNo, "provider rejected"); err != nil {
		t.Fatalf("mark refund failed: %v", err)
	}
	if err := refundRepository.RetryFailed(ctx, claimedAgain.RefundNo); err != nil {
		t.Fatalf("retry failed refund: %v", err)
	}
	retried, err := refundRepository.ClaimDue(ctx, time.Minute)
	if err != nil {
		t.Fatalf("claim retried refund: %v", err)
	}
	if retried == nil || retried.RefundNo != refund.RefundNo || retried.Attempts != 1 {
		t.Fatalf("retried refund = %+v", retried)
	}
}

func TestPaymentRepositoryEnqueuesDuplicateRefund(t *testing.T) {
	resetPaymentDatabase(t)
	ctx := context.Background()
	userID := insertUser(t, "buyer01")
	orderID := insertOrder(t, userID, 3998)
	repository := newPaymentRepository()

	payment, err := repository.CreatePending(ctx, uuid.NewString(), orderID, 3998)
	if err != nil {
		t.Fatalf("create pending payment: %v", err)
	}
	providerTransactionID := uuid.NewString()
	refund := model.NewDuplicateRefund(payment, providerTransactionID)
	if err := repository.EnqueueDuplicateRefund(ctx, refund); err != nil {
		t.Fatalf("enqueue duplicate refund: %v", err)
	}

	eventKey := "payment.refund_duplicate:" + payment.PaymentNo + ":" + providerTransactionID
	var topic string
	var payload []byte
	if err := testPool.QueryRow(
		ctx,
		`SELECT topic, payload FROM outbox_events WHERE event_key = $1`,
		eventKey,
	).Scan(&topic, &payload); err != nil {
		t.Fatalf("read duplicate refund event: %v", err)
	}
	if topic != outbox.TopicPaymentRefundDuplicate {
		t.Fatalf("topic = %q, want %q", topic, outbox.TopicPaymentRefundDuplicate)
	}
	var event struct {
		PaymentNo string `json:"payment_no"`
		RefundNo  string `json:"refund_no"`
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatalf("decode duplicate refund event: %v", err)
	}
	if event.PaymentNo != payment.PaymentNo || event.RefundNo != refund.RefundNo {
		t.Fatalf("duplicate refund event = %+v", event)
	}
}

func TestPaymentRepositoryRetriesDeadDuplicateRefundWithOriginalPayload(t *testing.T) {
	resetPaymentDatabase(t)
	ctx := context.Background()
	userID := insertUser(t, "buyer01")
	repository := newPaymentRepository()
	payment, err := repository.CreatePending(ctx, uuid.NewString(), insertOrder(t, userID, 3998), 3998)
	if err != nil {
		t.Fatalf("create pending payment: %v", err)
	}
	otherPayment, err := repository.CreatePending(ctx, uuid.NewString(), insertOrder(t, userID, 3998), 3998)
	if err != nil {
		t.Fatalf("create another payment: %v", err)
	}
	if err := repository.EnqueueDuplicateRefund(ctx, model.NewDuplicateRefund(payment, uuid.NewString())); err != nil {
		t.Fatalf("enqueue duplicate refund: %v", err)
	}
	outboxRepository := outbox.NewRepository(testPool)
	claim := func() outbox.Event {
		t.Helper()
		events, err := outboxRepository.Claim(ctx, 1, time.Minute)
		if err != nil || len(events) != 1 {
			t.Fatalf("claim one event = %+v/%v", events, err)
		}
		return events[0]
	}
	before := claim()
	nextAt := databasePast(t)
	if err := outboxRepository.MarkFailed(ctx, before.ID, before.Attempts, 1, nextAt, "retry budget exhausted", false); err != nil {
		t.Fatalf("dead-letter event: %v", err)
	}
	if err := repository.RetryDuplicateRefund(ctx, otherPayment.PaymentNo, before.ID); !errors.Is(err, apperr.ErrRefundNotFound) {
		t.Fatalf("retry on the wrong payment = %v", err)
	}
	if err := repository.RetryDuplicateRefund(ctx, payment.PaymentNo, before.ID); err != nil {
		t.Fatalf("retry duplicate refund: %v", err)
	}
	firstRetry := claim()
	if firstRetry.ID != before.ID || firstRetry.Key != before.Key || string(firstRetry.Payload) != string(before.Payload) ||
		firstRetry.Attempts != before.Attempts+1 || firstRetry.RetryBase != before.Attempts {
		t.Fatalf("retry did not retain identity and reset the retry budget: %+v", firstRetry)
	}
	if err := outboxRepository.MarkPublished(ctx, before.ID, before.Attempts); err != nil {
		t.Fatalf("complete stale claim: %v", err)
	}
	if err := outboxRepository.MarkFailed(ctx, firstRetry.ID, firstRetry.Attempts, 2, nextAt, "temporary", false); err != nil {
		t.Fatalf("fail the first retry: %v", err)
	}
	secondRetry := claim()
	if err := outboxRepository.MarkPublished(ctx, secondRetry.ID, secondRetry.Attempts); err != nil {
		t.Fatalf("publish retried event: %v", err)
	}
	if err := repository.RetryDuplicateRefund(ctx, payment.PaymentNo, secondRetry.ID); !errors.Is(err, apperr.ErrPaymentConflict) {
		t.Fatalf("retry published refund = %v", err)
	}
}

func databasePast(t *testing.T) time.Time {
	t.Helper()
	var timestamp time.Time
	if err := testPool.QueryRow(context.Background(), `SELECT now() - interval '1 second'`).Scan(&timestamp); err != nil {
		t.Fatalf("read database time: %v", err)
	}
	return timestamp
}

func newPaymentRepository() *paymentrepository.PaymentRepository {
	refundRepository := paymentrepository.NewRefundRepository(testPool)
	return paymentrepository.NewPaymentRepository(
		testPool,
		refundRepository,
		outbox.NewWriter(testPool),
	)
}

func insertUser(t *testing.T, username string) int {
	t.Helper()

	var userID int
	if err := testPool.QueryRow(
		context.Background(),
		`INSERT INTO users (username, password_hash) VALUES ($1, 'hash') RETURNING id`,
		username,
	).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return userID
}

func insertOrder(t *testing.T, userID int, amountCents int64) int {
	t.Helper()
	ctx := context.Background()

	var orderID int
	if err := testPool.QueryRow(ctx, `
INSERT INTO orders
    (user_id, checkout_key, request_hash, total_amount_cents, receiver_name, receiver_phone, shipping_address)
VALUES ($1, $2::uuid, $3, $4, 'Buyer', '13800000000', 'Shanghai')
RETURNING id`,
		userID, uuid.NewString(),
		strings.Repeat("a", 64),
		amountCents,
	).Scan(&orderID); err != nil {
		t.Fatalf("insert order: %v", err)
	}
	return orderID
}

func resetPaymentDatabase(t *testing.T) {
	t.Helper()

	const query = `TRUNCATE users, sessions, shops, shop_sessions, products, product_skus,
inventory_items, orders, sub_orders, order_item_snapshots, payments, refunds,
outbox_events RESTART IDENTITY CASCADE`
	if _, err := testPool.Exec(context.Background(), query); err != nil {
		t.Fatalf("reset payment database: %v", err)
	}
}
