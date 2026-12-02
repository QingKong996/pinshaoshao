//go:build integration

package e2e_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	cartinfra "pinshaoshao/internal/feature/cart/infrastructure"
	orderhttp "pinshaoshao/internal/feature/order/interface"
	paymenthttp "pinshaoshao/internal/feature/payment/interface"
	"strings"
	"testing"
	"time"

	"pinshaoshao/internal/coordination/cancellation"
	"pinshaoshao/internal/database"
	inventorymodule "pinshaoshao/internal/feature/inventory"
	logisticsmodule "pinshaoshao/internal/feature/logistics"
	ordermodule "pinshaoshao/internal/feature/order"

	paymentmodule "pinshaoshao/internal/feature/payment"

	productmodule "pinshaoshao/internal/feature/product"
	"pinshaoshao/internal/http/authctx"
	mockauth "pinshaoshao/internal/mock/auth"
	mocklogisticsmodule "pinshaoshao/internal/mock/logistics"
	mockpaymentmodule "pinshaoshao/internal/mock/payment"
	mockpaymentdto "pinshaoshao/internal/mock/payment/dto"
	"pinshaoshao/internal/outbox"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

var testWebhookSecret = strings.Repeat("s", 32)

const (
	testMockUsername = "mock-operator"
	testMockPassword = "mockpay-test-password"
)

var (
	testPool              *pgxpool.Pool
	testMockPayPool       *pgxpool.Pool
	testMockLogisticsPool *pgxpool.Pool
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	container, err := postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("pinshaoshao_e2e"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		slog.Error("start postgres container", "error", err)
		os.Exit(1)
	}

	dsn := container.MustConnectionString(ctx, "sslmode=disable")
	databaseNames := []string{
		"pinshaoshao_mockpay_e2e",
		"pinshaoshao_mocklogistics_e2e",
	}
	for _, databaseName := range databaseNames {
		if err := createDatabase(ctx, dsn, databaseName); err != nil {
			slog.Error("create test database", "database", databaseName, "error", err)
			os.Exit(1)
		}
	}

	mockPayDSN := databaseDSN(dsn, "pinshaoshao_mockpay_e2e")
	mockLogisticsDSN := databaseDSN(dsn, "pinshaoshao_mocklogistics_e2e")
	for position, migration := range []struct {
		dsn  string
		path string
	}{
		{dsn: dsn, path: filepath.Join("..", "..", "migrations")},
		{dsn: mockPayDSN, path: filepath.Join("..", "..", "migrations", "mockpay")},
		{dsn: mockLogisticsDSN, path: filepath.Join("..", "..", "migrations", "mocklogistics")},
	} {
		if err := migrate(ctx, migration.dsn, migration.path); err != nil {
			slog.Error("migrate test database", "position", position, "error", err)
			os.Exit(1)
		}
	}

	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		slog.Error("connect test database", "error", err)
		os.Exit(1)
	}
	testMockPayPool, err = pgxpool.New(ctx, mockPayDSN)
	if err != nil {
		slog.Error("connect mock payment test database", "error", err)
		os.Exit(1)
	}
	testMockLogisticsPool, err = pgxpool.New(ctx, mockLogisticsDSN)
	if err != nil {
		slog.Error("connect mock logistics test database", "error", err)
		os.Exit(1)
	}

	code := m.Run()

	testPool.Close()
	testMockPayPool.Close()
	testMockLogisticsPool.Close()
	if err := testcontainers.TerminateContainer(container); err != nil {
		slog.Error("terminate postgres container", "error", err)
	}
	os.Exit(code)
}

func migrate(ctx context.Context, dsn string, migrationPath string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	goose.SetLogger(goose.NopLogger())
	return goose.UpContext(ctx, db, migrationPath)
}

func createDatabase(ctx context.Context, dsn string, databaseName string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.ExecContext(
		ctx,
		fmt.Sprintf(`CREATE DATABASE "%s"`, databaseName),
	)
	return err
}

func databaseDSN(dsn string, databaseName string) string {
	parsed, err := url.Parse(dsn)
	if err != nil {
		panic(err)
	}
	parsed.Path = "/" + databaseName
	return parsed.String()
}

func TestPaymentHTTPFlow(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, unitPriceCents := insertSellableSKU(t)
	app := startTestApp(t, buyerID)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         2,
		"receiver_name":    "E2E Buyer",
		"receiver_phone":   "13800000000",
		"shipping_address": "E2E Street 1",
	}, http.StatusCreated, &order)
	if order.Status != "pending_payment" ||
		order.TotalAmountCents != unitPriceCents*2 ||
		len(order.SubOrders) != 1 ||
		order.SubOrders[0].Status != "pending_payment" {
		t.Fatalf("created order = %+v", order)
	}
	requireFrozenStock(t, skuID, 2)

	var payment paymenthttp.OrderPaymentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/payments", map[string]int{
		"order_id": order.ID,
	}, http.StatusCreated, &payment)
	if payment.Status != "pending" ||
		payment.OrderID != order.ID ||
		payment.AmountCents != order.TotalAmountCents {
		t.Fatalf("created payment = %+v", payment)
	}

	var session paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments/"+payment.PaymentNo+"/pay",
		nil,
		http.StatusOK,
		&session,
	)
	if session.PaymentNo != payment.PaymentNo ||
		session.Status != "pending" ||
		!session.AwaitingProviderResult ||
		session.ProviderTransactionID == nil ||
		*session.ProviderTransactionID == "" ||
		session.CheckoutURL == "" {
		t.Fatalf("payment session = %+v", session)
	}
	providerNo := *session.ProviderTransactionID
	checkoutURL, err := url.Parse(session.CheckoutURL)
	if err != nil {
		t.Fatalf("parse checkout URL: %v", err)
	}
	wantCheckoutPath := "/mockpay/checkout/" + providerNo
	if checkoutURL.Path != wantCheckoutPath {
		t.Fatalf("checkout path = %q, want %q", checkoutURL.Path, wantCheckoutPath)
	}

	if _, err := testPool.Exec(context.Background(),
		`UPDATE orders SET created_at = $2 WHERE id = $1`,
		order.ID, time.Now().Add(-29*time.Minute-30*time.Second).UTC(),
	); err != nil {
		t.Fatalf("move order into final payment minute: %v", err)
	}
	var reopened paymenthttp.OrderPaymentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/payments/"+payment.PaymentNo+"/pay", nil, http.StatusOK, &reopened)
	if reopened.Status != "pending" || reopened.CheckoutURL != session.CheckoutURL {
		t.Fatalf("reopened checkout = %+v, want existing checkout", reopened)
	}

	response, body := app.do(t, http.MethodGet, session.CheckoutURL, nil, "")
	if response.StatusCode != http.StatusOK ||
		!strings.Contains(string(body), "Pay now") {
		t.Fatalf("checkout response = %d/%s", response.StatusCode, body)
	}

	response, _ = app.do(t, http.MethodPost, session.CheckoutURL+"/pay", nil, "")
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("checkout pay status = %d, want 303", response.StatusCode)
	}
	if got := response.Header.Get("Location"); got != wantCheckoutPath {
		t.Fatalf("checkout redirect = %q, want %q", got, wantCheckoutPath)
	}

	var settled paymenthttp.OrderPaymentResponse
	waitFor(t, 10*time.Second, 50*time.Millisecond, func() bool {
		app.doJSON(
			t,
			http.MethodGet,
			"/api/v1/payments/"+payment.PaymentNo,
			nil,
			http.StatusOK,
			&settled,
		)
		return settled.Status == "succeeded"
	})
	if settled.ProviderTransactionID == nil ||
		*settled.ProviderTransactionID != providerNo ||
		settled.PaidAt == nil || settled.AwaitingProviderResult {
		t.Fatalf("settled payment = %+v", settled)
	}

	var paidOrder orderhttp.OrderResponse
	waitFor(t, 5*time.Second, 50*time.Millisecond, func() bool {
		app.doJSON(
			t,
			http.MethodGet,
			fmt.Sprintf("/api/v1/orders/%d", order.ID),
			nil,
			http.StatusOK,
			&paidOrder,
		)
		return paidOrder.Status == "paid" &&
			len(paidOrder.SubOrders) == 1 &&
			paidOrder.SubOrders[0].Status == "awaiting_shipment"
	})
	if paidOrder.PaidAt == nil {
		t.Fatalf("paid order has no paid_at: %+v", paidOrder)
	}
	requireFrozenStock(t, skuID, 2)

	var notifications mockpaymentdto.NotificationListResponse
	waitFor(t, 5*time.Second, 50*time.Millisecond, func() bool {
		app.doJSON(
			t,
			http.MethodGet,
			"/mockpay/api/v1/payments/"+providerNo+"/notifications",
			nil,
			http.StatusOK,
			&notifications,
		)
		for _, notification := range notifications.Items {
			if notification.Status == "succeeded" &&
				notification.EventType == "payment.paid" {
				return true
			}
		}
		return false
	})

	var replayed paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments/"+payment.PaymentNo+"/pay",
		nil,
		http.StatusOK,
		&replayed,
	)
	if replayed.Status != "succeeded" || replayed.CheckoutURL != "" {
		t.Fatalf("replayed payment session = %+v", replayed)
	}
}

func TestBackgroundReconciliationSettlesPaidPaymentWithoutWebhook(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKU(t)
	app := startTestAppWithReconciliation(t, buyerID, 25*time.Millisecond)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         1,
		"receiver_name":    "Reconcile Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Shenzhen",
	}, http.StatusCreated, &order)

	var payment paymenthttp.OrderPaymentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/payments", map[string]int{
		"order_id": order.ID,
	}, http.StatusCreated, &payment)
	var session paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments/"+payment.PaymentNo+"/pay",
		nil,
		http.StatusOK,
		&session,
	)
	if session.ProviderTransactionID == nil {
		t.Fatalf("payment session has no provider transaction: %+v", session)
	}
	providerNo := *session.ProviderTransactionID

	markMockPaymentPaid(t, providerNo)
	makePaymentReconciliationDue(t, payment.PaymentNo)

	var reconciled orderhttp.OrderResponse
	waitFor(t, 5*time.Second, 50*time.Millisecond, func() bool {
		app.doJSON(
			t,
			http.MethodGet,
			fmt.Sprintf("/api/v1/orders/%d", order.ID),
			nil,
			http.StatusOK,
			&reconciled,
		)
		return reconciled.Status == "paid"
	})
	if reconciled.Status != "paid" ||
		reconciled.PaidAt == nil ||
		len(reconciled.SubOrders) != 1 ||
		reconciled.SubOrders[0].Status != "awaiting_shipment" {
		t.Fatalf("reconciled order = %+v", reconciled)
	}

	var settled paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/orders/%d/payment", order.ID),
		nil,
		http.StatusOK,
		&settled,
	)
	if settled.Status != "succeeded" ||
		settled.ProviderTransactionID == nil ||
		*settled.ProviderTransactionID != providerNo {
		t.Fatalf("settled payment = %+v", settled)
	}

	var notificationCount int
	if err := testMockPayPool.QueryRow(
		context.Background(),
		`SELECT COUNT(*)::int
FROM mock_payment_notifications n
JOIN mock_payment_orders p ON p.id = n.payment_id
WHERE p.payment_no = $1::uuid`,
		providerNo,
	).Scan(&notificationCount); err != nil {
		t.Fatalf("count mock payment notifications: %v", err)
	}
	if notificationCount != 0 {
		t.Fatalf("mock payment notifications = %d, want 0", notificationCount)
	}
}

func TestBackgroundReconciliationSettlesPaidPayment(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKU(t)
	app := startTestAppWithReconciliation(t, buyerID, 25*time.Millisecond)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         1,
		"receiver_name":    "Worker Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Shenzhen",
	}, http.StatusCreated, &order)

	var payment paymenthttp.OrderPaymentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/payments", map[string]int{
		"order_id": order.ID,
	}, http.StatusCreated, &payment)
	var session paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments/"+payment.PaymentNo+"/pay",
		nil,
		http.StatusOK,
		&session,
	)
	if session.ProviderTransactionID == nil {
		t.Fatalf("payment session has no provider transaction: %+v", session)
	}

	markMockPaymentPaid(t, *session.ProviderTransactionID)
	waitFor(t, 10*time.Second, 25*time.Millisecond, func() bool {
		makePaymentReconciliationDue(t, payment.PaymentNo)

		var status string
		if err := testPool.QueryRow(
			context.Background(),
			`SELECT status::text FROM orders WHERE id = $1`,
			order.ID,
		).Scan(&status); err != nil {
			t.Fatalf("read reconciled order status: %v", err)
		}
		return status == "paid"
	})

	var paymentStatus string
	if err := testPool.QueryRow(
		context.Background(),
		`SELECT status::text FROM payments WHERE payment_no = $1::uuid`,
		payment.PaymentNo,
	).Scan(&paymentStatus); err != nil {
		t.Fatalf("read reconciled payment status: %v", err)
	}
	if paymentStatus != "succeeded" {
		t.Fatalf("payment status = %q, want succeeded", paymentStatus)
	}
}

func TestOrderCancellationClosesPaymentAndReleasesStock(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKU(t)
	app := startTestApp(t, buyerID)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         2,
		"receiver_name":    "Cancel Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Shenzhen",
	}, http.StatusCreated, &order)
	requireFrozenStock(t, skuID, 2)

	var payment paymenthttp.OrderPaymentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/payments", map[string]int{
		"order_id": order.ID,
	}, http.StatusCreated, &payment)

	var session paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments/"+payment.PaymentNo+"/pay",
		nil,
		http.StatusOK,
		&session,
	)
	if session.ProviderTransactionID == nil {
		t.Fatalf("payment session has no provider transaction: %+v", session)
	}
	providerNo := *session.ProviderTransactionID

	var cancelled orderhttp.OrderResponse
	app.doJSON(
		t,
		http.MethodPost,
		fmt.Sprintf("/api/v1/orders/%d/cancel", order.ID),
		nil,
		http.StatusOK,
		&cancelled,
	)
	if cancelled.Status != "cancelled" ||
		len(cancelled.SubOrders) != 1 ||
		cancelled.SubOrders[0].Status != "cancelled" {
		t.Fatalf("cancelled order = %+v", cancelled)
	}
	requireFrozenStock(t, skuID, 0)

	var closed paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodGet,
		"/api/v1/payments/"+payment.PaymentNo,
		nil,
		http.StatusOK,
		&closed,
	)
	if closed.Status != "closed" || closed.AwaitingProviderResult {
		t.Fatalf("closed payment = %+v", closed)
	}

	var providerPayment mockpaymentdto.PaymentResponse
	app.doJSON(
		t,
		http.MethodGet,
		"/mockpay/api/v1/payments/"+providerNo,
		nil,
		http.StatusOK,
		&providerPayment,
	)
	if providerPayment.Status != "closed" {
		t.Fatalf("provider payment = %+v, want closed", providerPayment)
	}

	var repeated paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments",
		map[string]int{"order_id": order.ID},
		http.StatusOK,
		&repeated,
	)
	if repeated.PaymentNo != payment.PaymentNo || repeated.Status != "closed" {
		t.Fatalf("repeated payment = %+v, want existing closed payment", repeated)
	}

	var replayed orderhttp.OrderResponse
	app.doJSON(
		t,
		http.MethodPost,
		fmt.Sprintf("/api/v1/orders/%d/cancel", order.ID),
		nil,
		http.StatusOK,
		&replayed,
	)
	if replayed.Status != "cancelled" {
		t.Fatalf("replayed cancellation = %+v", replayed)
	}
	requireFrozenStock(t, skuID, 0)
}

func TestZeroAmountOrderSkipsThirdPartyPayment(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, priceCents := insertSellableSKUWithPrice(t, 0)
	if priceCents != 0 {
		t.Fatalf("test SKU price = %d, want 0", priceCents)
	}
	app := startTestApp(t, buyerID)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         2,
		"receiver_name":    "Free Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Guangzhou",
	}, http.StatusCreated, &order)
	if order.Status != "paid" ||
		order.TotalAmountCents != 0 ||
		order.PaidAt == nil ||
		len(order.SubOrders) != 1 ||
		order.SubOrders[0].Status != "awaiting_shipment" {
		t.Fatalf("zero-amount order = %+v", order)
	}
	requireFrozenStock(t, skuID, 2)

	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments",
		map[string]int{"order_id": order.ID},
		http.StatusConflict,
		nil,
	)

	var paymentCount int
	if err := testPool.QueryRow(
		context.Background(),
		`SELECT COUNT(*)::int FROM payments WHERE order_id = $1`,
		order.ID,
	).Scan(&paymentCount); err != nil {
		t.Fatalf("count payments: %v", err)
	}
	if paymentCount != 0 {
		t.Fatalf("payment count = %d, want 0", paymentCount)
	}
}

func TestExpiredPaymentIsRefundedAfterSettlementRejected(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKU(t)
	app := startTestApp(t, buyerID)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         2,
		"receiver_name":    "Late Payment Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Shenzhen",
	}, http.StatusCreated, &order)

	var payment paymenthttp.OrderPaymentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/payments", map[string]int{
		"order_id": order.ID,
	}, http.StatusCreated, &payment)

	var session paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments/"+payment.PaymentNo+"/pay",
		nil,
		http.StatusOK,
		&session,
	)
	if session.CheckoutURL == "" {
		t.Fatalf("payment session has no checkout URL: %+v", session)
	}
	if _, err := testPool.Exec(
		context.Background(),
		`UPDATE orders SET created_at = now() - interval '31 minutes' WHERE id = $1`,
		order.ID,
	); err != nil {
		t.Fatalf("expire order: %v", err)
	}

	response, body := app.do(t, http.MethodPost, session.CheckoutURL+"/pay", nil, "")
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("checkout pay status = %d, want 303, body = %s", response.StatusCode, body)
	}

	var refunded paymenthttp.OrderPaymentResponse
	waitFor(t, 10*time.Second, 50*time.Millisecond, func() bool {
		app.doJSON(
			t,
			http.MethodGet,
			"/api/v1/payments/"+payment.PaymentNo,
			nil,
			http.StatusOK,
			&refunded,
		)
		return refunded.Status == "succeeded" &&
			refunded.Refund != nil &&
			refunded.Refund.Status == "succeeded"
	})
	requireFrozenStock(t, skuID, 0)
	if refunded.Refund.ProviderRefundNo == nil ||
		refunded.Refund.RefundedAt == nil {
		t.Fatalf("refunded payment = %+v", refunded)
	}

	var cancelled orderhttp.OrderResponse
	app.doJSON(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/orders/%d", order.ID),
		nil,
		http.StatusOK,
		&cancelled,
	)
	if cancelled.Status != "cancelled" ||
		len(cancelled.SubOrders) != 1 ||
		cancelled.SubOrders[0].Status != "cancelled" {
		t.Fatalf("expired order = %+v, want cancelled", cancelled)
	}
}

func TestLatePaymentRefundsCancelledOrder(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKU(t)
	app := startTestApp(t, buyerID)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         2,
		"receiver_name":    "Refund Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Shenzhen",
	}, http.StatusCreated, &order)

	var payment paymenthttp.OrderPaymentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/payments", map[string]int{
		"order_id": order.ID,
	}, http.StatusCreated, &payment)

	var session paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments/"+payment.PaymentNo+"/pay",
		nil,
		http.StatusOK,
		&session,
	)
	if session.CheckoutURL == "" {
		t.Fatalf("payment session has no checkout URL: %+v", session)
	}
	if _, err := testPool.Exec(
		context.Background(),
		`UPDATE inventory_items SET frozen_stock = 0 WHERE sku_id = $1`,
		skuID,
	); err != nil {
		t.Fatalf("release stock: %v", err)
	}
	if _, err := testPool.Exec(
		context.Background(),
		`UPDATE sub_orders SET status = 'cancelled' WHERE order_id = $1`,
		order.ID,
	); err != nil {
		t.Fatalf("cancel sub-order: %v", err)
	}
	if _, err := testPool.Exec(
		context.Background(),
		`UPDATE orders SET status = 'cancelled' WHERE id = $1`,
		order.ID,
	); err != nil {
		t.Fatalf("cancel order: %v", err)
	}

	response, body := app.do(t, http.MethodPost, session.CheckoutURL+"/pay", nil, "")
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("checkout pay status = %d, want 303, body = %s", response.StatusCode, body)
	}

	var refunded paymenthttp.OrderPaymentResponse
	waitFor(t, 10*time.Second, 50*time.Millisecond, func() bool {
		app.doJSON(
			t,
			http.MethodGet,
			"/api/v1/payments/"+payment.PaymentNo,
			nil,
			http.StatusOK,
			&refunded,
		)
		return refunded.Refund != nil &&
			refunded.Refund.Status == "succeeded"
	})
	if refunded.Status != "succeeded" ||
		refunded.Refund.ProviderRefundNo == nil ||
		refunded.Refund.RefundedAt == nil {
		t.Fatalf("refunded payment = %+v", refunded)
	}
	app.doJSON(t, http.MethodPost, fmt.Sprintf("/api/v1/orders/%d/cancel", order.ID), nil, http.StatusOK, &order)
	if order.Status != "cancelled" {
		t.Fatalf("cancelled order = %+v", order)
	}
	requireFrozenStock(t, skuID, 0)
}

func TestTimelyPaymentSettledAfterOrderTTLClockIsNotRefunded(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKU(t)
	app := startTestAppWithReconciliation(t, buyerID, 25*time.Millisecond)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         2,
		"receiver_name":    "Boundary Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Shenzhen",
	}, http.StatusCreated, &order)

	var payment paymenthttp.OrderPaymentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/payments", map[string]int{
		"order_id": order.ID,
	}, http.StatusCreated, &payment)
	var session paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments/"+payment.PaymentNo+"/pay",
		nil,
		http.StatusOK,
		&session,
	)
	providerNo := *session.ProviderTransactionID

	var createdAt time.Time
	if err := testPool.QueryRow(
		context.Background(),
		`UPDATE orders SET created_at = now() - interval '31 minutes' WHERE id = $1 RETURNING created_at`,
		order.ID,
	).Scan(&createdAt); err != nil {
		t.Fatalf("backdate order: %v", err)
	}
	paidAt := createdAt.Add(29*time.Minute + 50*time.Second).UTC()
	if _, err := testMockPayPool.Exec(
		context.Background(),
		`UPDATE mock_payment_orders
SET status = 'paid', paid_at = $2, updated_at = $2
WHERE payment_no = $1::uuid AND status = 'pending'`,
		providerNo,
		paidAt,
	); err != nil {
		t.Fatalf("mark mock payment paid before deadline: %v", err)
	}
	makePaymentReconciliationDue(t, payment.PaymentNo)

	var settledOrder orderhttp.OrderResponse
	waitFor(t, 5*time.Second, 50*time.Millisecond, func() bool {
		app.doJSON(
			t,
			http.MethodGet,
			fmt.Sprintf("/api/v1/orders/%d", order.ID),
			nil,
			http.StatusOK,
			&settledOrder,
		)
		return settledOrder.Status == "paid"
	})
	if settledOrder.Status != "paid" ||
		len(settledOrder.SubOrders) != 1 ||
		settledOrder.SubOrders[0].Status != "awaiting_shipment" {
		t.Fatalf("order = %+v, want paid", settledOrder)
	}
	requireFrozenStock(t, skuID, 2)

	var settledPayment paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodGet,
		"/api/v1/payments/"+payment.PaymentNo,
		nil,
		http.StatusOK,
		&settledPayment,
	)
	if settledPayment.Status != "succeeded" || settledPayment.Refund != nil {
		t.Fatalf("payment = %+v, want succeeded without refund", settledPayment)
	}
}

func TestCancelOrderSettlesInsteadOfCancellingWhenProviderAlreadyPaid(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKU(t)
	app := startTestApp(t, buyerID)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         2,
		"receiver_name":    "Race Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Shenzhen",
	}, http.StatusCreated, &order)

	var payment paymenthttp.OrderPaymentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/payments", map[string]int{
		"order_id": order.ID,
	}, http.StatusCreated, &payment)
	var session paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments/"+payment.PaymentNo+"/pay",
		nil,
		http.StatusOK,
		&session,
	)
	markMockPaymentPaid(t, *session.ProviderTransactionID)

	app.doJSON(
		t,
		http.MethodPost,
		fmt.Sprintf("/api/v1/orders/%d/cancel", order.ID),
		nil,
		http.StatusConflict,
		nil,
	)

	var paidOrder orderhttp.OrderResponse
	app.doJSON(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/orders/%d", order.ID),
		nil,
		http.StatusOK,
		&paidOrder,
	)
	if paidOrder.Status != "paid" {
		t.Fatalf("order = %+v, want paid", paidOrder)
	}
	requireFrozenStock(t, skuID, 2)
}

func TestReconcileCancelsPendingOrderWhenProviderClosedAndRecoversMissingTx(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKU(t)
	app := startTestAppWithReconciliation(t, buyerID, 25*time.Millisecond)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         1,
		"receiver_name":    "Closed Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Shenzhen",
	}, http.StatusCreated, &order)

	var payment paymenthttp.OrderPaymentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/payments", map[string]int{
		"order_id": order.ID,
	}, http.StatusCreated, &payment)
	var session paymenthttp.OrderPaymentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/payments/"+payment.PaymentNo+"/pay",
		nil,
		http.StatusOK,
		&session,
	)
	providerNo := *session.ProviderTransactionID

	// Simulate crash before provider_transaction_id was stored locally, while MockPay was closed.
	if _, err := testPool.Exec(
		context.Background(),
		`UPDATE payments SET provider_transaction_id = NULL WHERE payment_no = $1::uuid`,
		payment.PaymentNo,
	); err != nil {
		t.Fatalf("clear provider transaction: %v", err)
	}
	app.doJSON(
		t,
		http.MethodPost,
		"/mockpay/api/v1/payments/"+providerNo+"/close",
		nil,
		http.StatusOK,
		nil,
	)
	makePaymentReconciliationDue(t, payment.PaymentNo)

	var cancelledOrder orderhttp.OrderResponse
	waitFor(t, 5*time.Second, 50*time.Millisecond, func() bool {
		app.doJSON(
			t,
			http.MethodGet,
			fmt.Sprintf("/api/v1/orders/%d", order.ID),
			nil,
			http.StatusOK,
			&cancelledOrder,
		)
		return cancelledOrder.Status == "cancelled"
	})
	if cancelledOrder.Status != "cancelled" {
		t.Fatalf("order = %+v, want cancelled after provider closed", cancelledOrder)
	}
	requireFrozenStock(t, skuID, 0)
}

type testApp struct {
	serverURL          string
	mockPayToken       string
	mockLogisticsToken string
	client             *http.Client
}

func startTestApp(t *testing.T, userID int) *testApp {
	t.Helper()
	return startTestAppWithReconciliation(t, userID, time.Hour)
}

func startTestAppWithReconciliation(
	t *testing.T,
	userID int,
	reconciliationInterval time.Duration,
) *testApp {
	t.Helper()

	server := httptest.NewUnstartedServer(nil)
	t.Cleanup(server.Close)
	baseURL := "http://" + server.Listener.Addr().String()

	inventoryModule := inventorymodule.NewModule(testPool)
	productModule := productmodule.NewModule(testPool, inventoryModule.Lifecycle())
	orderModule := ordermodule.NewModule(
		testPool,
		cartinfra.NewCartRepository(testPool),
		productModule.Catalog(),
		inventoryModule.Reservation(),
	)
	paymentModule, err := paymentmodule.NewModule(
		testPool,
		orderModule.PaymentLifecycle(),
		paymentmodule.Config{
			GatewayBaseURL:         baseURL,
			WebhookSecret:          testWebhookSecret,
			NotifyURL:              baseURL + "/api/v1/payment/webhook",
			ReturnURLBase:          "http://127.0.0.1:4173",
			HTTPClient:             &http.Client{Timeout: 5 * time.Second},
			GatewayUsername:        testMockUsername,
			GatewayPassword:        testMockPassword,
			ReconciliationInterval: reconciliationInterval,
			ReconciliationBatch:    10,
			RefundInterval:         25 * time.Millisecond,
			RefundBatch:            10,
		},
		outbox.NewWriter(testPool),
	)
	if err != nil {
		t.Fatalf("create payment module: %v", err)
	}
	cancellationService := cancellation.NewService(
		orderModule.CancellationOrderPort(),
		inventoryModule.CancellationReservation(),
		paymentModule.PaymentCloser(),
		paymentModule.PaymentProviderCloser(),
		database.NewTransactor(testPool),
	)
	orderModule.SetCancellation(cancellationService)
	paymentModule.SetOrderLifecycle(cancellationService)
	logisticsModule, err := logisticsmodule.NewModule(
		testPool,
		orderModule.ShippingLifecycle(),
		logisticsmodule.Config{
			GatewayBaseURL:   baseURL,
			WebhookSecret:    testWebhookSecret,
			NotifyURL:        baseURL + "/api/v1/logistics/webhook",
			HTTPClient:       &http.Client{Timeout: 5 * time.Second},
			GatewayUsername:  testMockUsername,
			GatewayPassword:  testMockPassword,
			DispatchInterval: 25 * time.Millisecond,
		},
	)
	if err != nil {
		t.Fatalf("create logistics module: %v", err)
	}
	mockPaymentModule, err := mockpaymentmodule.NewModule(testMockPayPool, mockpaymentmodule.Config{
		WebhookSecret:            testWebhookSecret,
		PublicBaseURL:            baseURL,
		NotifyAllowedURLs:        baseURL + "/api/v1/payment/webhook",
		NotificationPollInterval: 25 * time.Millisecond,
		ExpiryPollInterval:       time.Hour,
		NotificationRetryDelays:  []time.Duration{50 * time.Millisecond},
		Auth: mockauth.Config{
			Username: testMockUsername,
			Password: testMockPassword,
		},
	})
	if err != nil {
		t.Fatalf("create mock payment module: %v", err)
	}
	mockLogisticsModule, err := mocklogisticsmodule.NewModule(testMockLogisticsPool, mocklogisticsmodule.Config{
		WebhookSecret:            testWebhookSecret,
		NotifyAllowedURLs:        baseURL + "/api/v1/logistics/webhook",
		NotificationPollInterval: 25 * time.Millisecond,
		NotificationRetryDelays:  []time.Duration{50 * time.Millisecond},
		HTTPClient:               &http.Client{Timeout: 5 * time.Second},
		Auth: mockauth.Config{
			Username: testMockUsername,
			Password: testMockPassword,
		},
	})
	if err != nil {
		t.Fatalf("create mock logistics module: %v", err)
	}
	if err := mockPaymentModule.BootstrapAuth(context.Background()); err != nil {
		t.Fatalf("bootstrap mock payment auth: %v", err)
	}
	if err := mockLogisticsModule.BootstrapAuth(context.Background()); err != nil {
		t.Fatalf("bootstrap mock logistics auth: %v", err)
	}
	workerCtx, stopWorkers := context.WithCancel(context.Background())
	outboxWorker := outbox.NewWorker(
		outbox.NewRepository(testPool),
		paymentModule.OutboxHandlers(),
		outbox.WorkerConfig{
			PollInterval: 25 * time.Millisecond,
			BatchSize:    10,
		},
	)
	outboxWorker.Start(workerCtx)
	cancellationWorker := cancellation.NewExpiryWorker(cancellationService, time.Minute, 100)
	cancellationWorker.Start(workerCtx)
	paymentModule.StartBackgroundWorkers(workerCtx)
	logisticsModule.StartBackgroundWorkers(workerCtx)
	mockPaymentModule.Start(workerCtx)
	mockLogisticsModule.Start(workerCtx)
	t.Cleanup(func() {
		stopWorkers()
		cancellationWorker.Stop()
		paymentModule.StopBackgroundWorkers()
		logisticsModule.StopBackgroundWorkers()
		outboxWorker.Stop()
		mockPaymentModule.Stop()
		mockLogisticsModule.Stop()
	})

	var shopID int
	if err := testPool.QueryRow(
		context.Background(),
		`SELECT id FROM shops ORDER BY id LIMIT 1`,
	).Scan(&shopID); err != nil {
		t.Fatalf("read test shop: %v", err)
	}
	router := gin.New()
	auth := func(ctx *gin.Context) {
		ctx.Set(authctx.UserIDKey, userID)
		ctx.Set(authctx.ShopIDKey, shopID)
		ctx.Next()
	}
	orderModule.Register(router, auth)
	paymentModule.Register(router, auth)
	logisticsModule.Register(router, auth)
	logisticsModule.RegisterMerchant(router, auth)
	mockPaymentModule.Register(router, mockPaymentModule.AuthMiddleware())
	mockLogisticsModule.Register(router, mockLogisticsModule.AuthMiddleware())
	server.Config.Handler = router
	server.Start()
	mockPayToken := loginMockService(t, baseURL, "/mockpay/api/v1/auth/login")
	mockLogisticsToken := loginMockService(
		t,
		baseURL,
		"/mocklogistics/api/v1/auth/login",
	)

	return &testApp{
		serverURL:          baseURL,
		mockPayToken:       mockPayToken,
		mockLogisticsToken: mockLogisticsToken,
		client: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func loginMockService(t *testing.T, baseURL string, loginPath string) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"username": testMockUsername,
		"password": testMockPassword,
	})
	if err != nil {
		t.Fatalf("encode mock login: %v", err)
	}
	request, err := http.NewRequest(
		http.MethodPost,
		baseURL+loginPath,
		bytes.NewReader(body),
	)
	if err != nil {
		t.Fatalf("create mock login request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("login mock service: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		responseBody, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
		t.Fatalf("mock login status = %d, body = %s", response.StatusCode, responseBody)
	}
	var result struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode mock login: %v", err)
	}
	return result.Token
}

func (a *testApp) doJSON(
	t *testing.T,
	method string,
	target string,
	input any,
	wantStatus int,
	output any,
) {
	t.Helper()

	var body []byte
	var err error
	contentType := ""
	if input != nil {
		body, err = json.Marshal(input)
		if err != nil {
			t.Fatalf("encode request: %v", err)
		}
		contentType = "application/json"
	}
	response, responseBody := a.do(t, method, target, body, contentType)
	if response.StatusCode != wantStatus {
		t.Fatalf(
			"%s %s status = %d, want %d, body = %s",
			method,
			target,
			response.StatusCode,
			wantStatus,
			responseBody,
		)
	}
	if output == nil {
		return
	}
	if err := json.Unmarshal(responseBody, output); err != nil {
		t.Fatalf("decode %s %s response: %v", method, target, err)
	}
}

func (a *testApp) do(
	t *testing.T,
	method string,
	target string,
	body []byte,
	contentType string,
) (*http.Response, []byte) {
	t.Helper()

	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		target = a.serverURL + target
	}
	request, err := http.NewRequestWithContext(
		context.Background(),
		method,
		target,
		bytes.NewReader(body),
	)
	if err != nil {
		t.Fatalf("create %s %s request: %v", method, target, err)
	}
	token := "e2e-session"
	switch {
	case strings.Contains(target, "/mockpay/api/"):
		token = a.mockPayToken
	case strings.Contains(target, "/mocklogistics/api/"):
		token = a.mockLogisticsToken
	}
	request.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	response, err := a.client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		t.Fatalf("read %s %s response: %v", method, target, err)
	}
	return response, responseBody
}

func waitFor(t *testing.T, timeout time.Duration, interval time.Duration, check func() bool) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(interval)
	}
	t.Fatal("condition was not met before timeout")
}

func markMockPaymentPaid(t *testing.T, providerPaymentNo string) {
	t.Helper()

	tag, err := testMockPayPool.Exec(
		context.Background(),
		`UPDATE mock_payment_orders
SET status = 'paid', paid_at = now(), updated_at = now()
WHERE payment_no = $1::uuid AND status = 'pending'`,
		providerPaymentNo,
	)
	if err != nil {
		t.Fatalf("mark mock payment paid: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("marked mock payments = %d, want 1", tag.RowsAffected())
	}
}

func makePaymentReconciliationDue(t *testing.T, paymentNo string) {
	t.Helper()

	if _, err := testPool.Exec(
		context.Background(),
		`UPDATE payments
SET reconciliation_next_at = now() - interval '1 second'
WHERE payment_no = $1::uuid`,
		paymentNo,
	); err != nil {
		t.Fatalf("make payment reconciliation due: %v", err)
	}
}

func insertBuyer(t *testing.T) int {
	t.Helper()

	var userID int
	if err := testPool.QueryRow(
		context.Background(),
		`INSERT INTO users (username, password_hash, email)
VALUES ('e2e-buyer', 'hash', 'e2e-buyer@example.com')
RETURNING id`,
	).Scan(&userID); err != nil {
		t.Fatalf("insert buyer: %v", err)
	}
	return userID
}

func insertSellableSKU(t *testing.T) (int, int64) {
	t.Helper()
	return insertSellableSKUWithPrice(t, 1999)
}

func insertSellableSKUWithPrice(t *testing.T, priceCents int64) (int, int64) {
	t.Helper()
	ctx := context.Background()

	var shopID int
	if err := testPool.QueryRow(ctx, `INSERT INTO shops (username, password_hash, email, name)
VALUES ('e2e-shop', 'hash', 'e2e-shop@example.com', 'E2E Shop')
RETURNING id`).Scan(&shopID); err != nil {
		t.Fatalf("insert shop: %v", err)
	}

	var productID int
	if err := testPool.QueryRow(ctx, `INSERT INTO products (shop_id, name, status)
VALUES ($1, 'E2E Product', 'on_shelf')
RETURNING id`, shopID).Scan(&productID); err != nil {
		t.Fatalf("insert product: %v", err)
	}

	var skuID int
	if err := testPool.QueryRow(ctx, `INSERT INTO product_skus
    (product_id, specs, price_cents, is_enabled)
VALUES ($1, '{"Size":"M"}'::jsonb, $2, true)
RETURNING id`, productID, priceCents).Scan(&skuID); err != nil {
		t.Fatalf("insert SKU: %v", err)
	}
	if _, err := testPool.Exec(
		ctx,
		`INSERT INTO inventory_items (sku_id, total_stock) VALUES ($1, 10)`,
		skuID,
	); err != nil {
		t.Fatalf("insert inventory: %v", err)
	}
	return skuID, priceCents
}

func requireOutboxPublished(t *testing.T, eventKey string) {
	t.Helper()

	var status string
	waitFor(t, 5*time.Second, 25*time.Millisecond, func() bool {
		err := testPool.QueryRow(
			context.Background(),
			`SELECT status FROM outbox_events WHERE event_key = $1`,
			eventKey,
		).Scan(&status)
		return err == nil && status == "published"
	})
	if status != "published" {
		t.Fatalf("outbox event %q status = %q, want published", eventKey, status)
	}
}

func requireFrozenStock(t *testing.T, skuID int, want int) {
	t.Helper()

	var frozen int
	if err := testPool.QueryRow(
		context.Background(),
		`SELECT frozen_stock FROM inventory_items WHERE sku_id = $1`,
		skuID,
	).Scan(&frozen); err != nil {
		t.Fatalf("read frozen stock: %v", err)
	}
	if frozen != want {
		t.Fatalf("frozen stock = %d, want %d", frozen, want)
	}
}

func resetDatabase(t *testing.T) {
	t.Helper()

	const query = `TRUNCATE outbox_events, shipment_events, shipments, refunds, payments,
order_item_snapshots, sub_orders, orders, inventory_items, product_skus, products,
product_categories, shop_sessions, shops, sessions, users RESTART IDENTITY CASCADE`
	if _, err := testPool.Exec(context.Background(), query); err != nil {
		t.Fatalf("reset database: %v", err)
	}
	if _, err := testMockPayPool.Exec(
		context.Background(),
		`TRUNCATE mock_payment_refunds, mock_payment_notifications, mock_payment_orders
RESTART IDENTITY CASCADE`,
	); err != nil {
		t.Fatalf("reset mock payment database: %v", err)
	}
	if _, err := testMockLogisticsPool.Exec(
		context.Background(),
		`TRUNCATE mock_logistics_notifications, mock_logistics_events, mock_shipments RESTART IDENTITY CASCADE`,
	); err != nil {
		t.Fatalf("reset mock logistics database: %v", err)
	}
}
