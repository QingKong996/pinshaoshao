//go:build integration

package infrastructure_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	paymentinfra "pinshaoshao/internal/feature/payment/infrastructure"
	"strings"
	"testing"
	"time"

	"pinshaoshao/internal/feature/payment/domain"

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
	if payment.Status != domain.PaymentStatusPending ||
		payment.OrderID != orderID ||
		payment.AmountCents != 3998 {
		t.Fatalf("payment = %+v", payment)
	}

	if _, err := repository.GetForUser(ctx, userID, paymentNo); err != nil {
		t.Fatalf("get payment for user: %v", err)
	}
	otherUserID := insertUser(t, "buyer02")
	if _, err := repository.GetForUser(ctx, otherUserID, paymentNo); !errors.Is(err, domain.ErrPaymentNotFound) {
		t.Fatalf("other user error = %v, want %v", err, domain.ErrPaymentNotFound)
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
	if paid.Status != domain.PaymentStatusSucceeded ||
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
	if err := repository.SaveClosed(ctx, &domain.Payment{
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
		target.Status != domain.PaymentStatusClosed ||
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
		domain.ErrPaymentProviderUnavailable.Error(),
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
	refundRepository := paymentinfra.NewRefundRepository(testPool)

	payment, err := repository.CreatePending(ctx, uuid.NewString(), orderID, 3998)
	if err != nil {
		t.Fatalf("create pending payment: %v", err)
	}
	refund, err := repository.EnsureCancelledRefund(ctx, payment)
	if err != nil {
		t.Fatalf("ensure cancelled refund: %v", err)
	}
	if refund.Status != domain.RefundStatusPending || refund.AmountCents != 3998 {
		t.Fatalf("refund = %+v", refund)
	}

	claimed, err := refundRepository.ClaimDue(ctx, time.Minute)
	if err != nil {
		t.Fatalf("claim due refund: %v", err)
	}
	if claimed == nil || claimed.RefundNo != refund.RefundNo || claimed.Attempts != 1 {
		t.Fatalf("claimed refund = %+v", claimed)
	}
	if recorded, err := refundRepository.Reschedule(
		ctx,
		claimed.RefundNo,
		claimed.NextAttemptAt,
		databasePast(t),
		"temporary error",
		false,
	); err != nil || !recorded {
		t.Fatalf("reschedule refund: recorded = %t, err = %v", recorded, err)
	}
	claimedAgain, err := refundRepository.ClaimDue(ctx, time.Minute)
	if err != nil {
		t.Fatalf("claim rescheduled refund: %v", err)
	}
	if claimedAgain == nil || claimedAgain.Attempts != 2 {
		t.Fatalf("claimed again = %+v", claimedAgain)
	}
	if recorded, err := refundRepository.MarkFailed(ctx, claimedAgain.RefundNo, claimedAgain.NextAttemptAt, "provider rejected"); err != nil || !recorded {
		t.Fatalf("mark refund failed: recorded = %t, err = %v", recorded, err)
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
	if recorded, err := refundRepository.Reschedule(ctx, retried.RefundNo, retried.NextAttemptAt, databasePast(t), "provider result unknown", true); err != nil || !recorded {
		t.Fatalf("stop refund retry: recorded = %t, err = %v", recorded, err)
	}
	stopped, err := refundRepository.GetByPayment(ctx, payment.ID)
	if err != nil || stopped == nil || stopped.RetryStoppedAt == nil || stopped.Status != domain.RefundStatusPending {
		t.Fatalf("refund awaiting review = %+v, err = %v", stopped, err)
	}
	if due, err := refundRepository.ClaimDue(ctx, time.Minute); err != nil || due != nil {
		t.Fatalf("claim stopped refund = %+v, err = %v", due, err)
	}
	if err := repository.RetryRefundForPayment(ctx, payment.PaymentNo); err != nil {
		t.Fatalf("manually retry refund after review: %v", err)
	}
	resumed, err := refundRepository.ClaimDue(ctx, time.Minute)
	if err != nil || resumed == nil || resumed.RefundNo != refund.RefundNo || resumed.RetryStoppedAt != nil || resumed.Attempts != 1 {
		t.Fatalf("resumed refund = %+v, err = %v", resumed, err)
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
	refund := domain.NewDuplicateRefund(payment, providerTransactionID)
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
	if err := repository.EnqueueDuplicateRefund(ctx, domain.NewDuplicateRefund(payment, uuid.NewString())); err != nil {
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
	if dead, err := outboxRepository.MarkFailed(ctx, before.ID, before.Attempts, 1, nextAt, "retry budget exhausted", false); err != nil || !dead {
		t.Fatalf("dead-letter event: dead = %t, error = %v", dead, err)
	}
	if err := repository.RetryDuplicateRefund(ctx, otherPayment.PaymentNo, before.ID); !errors.Is(err, domain.ErrRefundNotFound) {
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
	if dead, err := outboxRepository.MarkFailed(ctx, firstRetry.ID, firstRetry.Attempts, 2, nextAt, "temporary", false); err != nil || dead {
		t.Fatalf("fail the first retry: dead = %t, error = %v", dead, err)
	}
	secondRetry := claim()
	if err := outboxRepository.MarkPublished(ctx, secondRetry.ID, secondRetry.Attempts); err != nil {
		t.Fatalf("publish retried event: %v", err)
	}
	if err := repository.RetryDuplicateRefund(ctx, payment.PaymentNo, secondRetry.ID); !errors.Is(err, domain.ErrPaymentConflict) {
		t.Fatalf("retry published refund = %v", err)
	}
}

func TestPaymentRepositoryListsDeadDuplicateRefunds(t *testing.T) {
	resetPaymentDatabase(t)
	ctx := context.Background()
	userID := insertUser(t, "buyer01")
	repository := newPaymentRepository()
	payment, err := repository.CreatePending(ctx, uuid.NewString(), insertOrder(t, userID, 3998), 3998)
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}

	refunds := []domain.DuplicateRefund{
		domain.NewDuplicateRefund(payment, uuid.NewString()),
		domain.NewDuplicateRefund(payment, uuid.NewString()),
	}
	for _, refund := range refunds {
		if err := repository.EnqueueDuplicateRefund(ctx, refund); err != nil {
			t.Fatalf("enqueue duplicate refund: %v", err)
		}
	}
	if err := outbox.NewWriter(testPool).Enqueue(ctx, outbox.Event{
		Key:           "unrelated-provider-close",
		Topic:         outbox.TopicPaymentCloseProvider,
		AggregateType: "payment",
		AggregateID:   payment.ID,
		Payload:       []byte(`{}`),
	}); err != nil {
		t.Fatalf("enqueue unrelated event: %v", err)
	}

	outboxRepository := outbox.NewRepository(testPool)
	events, err := outboxRepository.Claim(ctx, 3, time.Minute)
	if err != nil || len(events) != 3 {
		t.Fatalf("claimed events = %v, error = %v", events, err)
	}
	nextAt := databasePast(t)
	for _, event := range events {
		if dead, err := outboxRepository.MarkFailed(ctx, event.ID, event.Attempts, 1, nextAt, "provider unavailable", false); err != nil || !dead {
			t.Fatalf("dead-letter event %d: dead = %t, error = %v", event.ID, dead, err)
		}
	}
	if _, err := testPool.Exec(ctx, `UPDATE outbox_events SET updated_at = $1`, nextAt); err != nil {
		t.Fatalf("set a common dead-letter timestamp: %v", err)
	}

	var newestEventID int64
	for index, expected := range []domain.DuplicateRefund{refunds[1], refunds[0]} {
		items, total, err := repository.ListDeadDuplicateRefunds(ctx, index+1, 1)
		if err != nil || total != 2 || len(items) != 1 {
			t.Fatalf("dead refund page %d: items = %+v, total = %d, error = %v", index+1, items, total, err)
		}
		item := items[0]
		if item.PaymentNo != payment.PaymentNo || item.RefundNo != expected.RefundNo ||
			item.ProviderTransactionID != expected.ProviderTransactionID || item.Attempts != 1 ||
			item.LastError != "provider unavailable" || !item.DeadAt.Equal(nextAt) {
			t.Fatalf("unexpected dead refund: %+v", item)
		}
		if index == 0 {
			newestEventID = item.EventID
		}
	}
	if err := repository.RetryDuplicateRefund(ctx, payment.PaymentNo, newestEventID); err != nil {
		t.Fatalf("retry listed refund: %v", err)
	}
	items, total, err := repository.ListDeadDuplicateRefunds(ctx, 1, 10)
	if err != nil || total != 1 || len(items) != 1 || items[0].RefundNo != refunds[0].RefundNo {
		t.Fatalf("dead refunds after retry: items = %+v, total = %d, error = %v", items, total, err)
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

func newPaymentRepository() *paymentinfra.PaymentRepository {
	refundRepository := paymentinfra.NewRefundRepository(testPool)
	return paymentinfra.NewPaymentRepository(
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
