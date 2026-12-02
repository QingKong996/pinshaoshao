//go:build integration

package e2e_test

import (
	"context"
	"fmt"
	"net/http"
	logisticshttp "pinshaoshao/internal/feature/logistics/interface"
	orderhttp "pinshaoshao/internal/feature/order/interface"
	paymenthttp "pinshaoshao/internal/feature/payment/interface"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLogisticsHTTPFlow(t *testing.T) {
	resetDatabase(t)
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKU(t)
	app := startTestApp(t, buyerID)
	shippingAddress := strings.Repeat("地址", 500)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         2,
		"receiver_name":    "Logistics Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": shippingAddress,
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
	response, body := app.do(
		t,
		http.MethodPost,
		session.CheckoutURL+"/pay",
		nil,
		"",
	)
	if response.StatusCode != http.StatusSeeOther {
		t.Fatalf("checkout pay status = %d, body = %s", response.StatusCode, body)
	}
	waitFor(t, 10*time.Second, 50*time.Millisecond, func() bool {
		var paid orderhttp.OrderResponse
		app.doJSON(
			t,
			http.MethodGet,
			fmt.Sprintf("/api/v1/orders/%d", order.ID),
			nil,
			http.StatusOK,
			&paid,
		)
		return paid.Status == "paid" &&
			paid.SubOrders[0].Status == "awaiting_shipment"
	})

	subOrderID := order.SubOrders[0].ID
	var shipment logisticshttp.ShipmentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/merchant/shipments",
		map[string]any{
			"sub_order_id": subOrderID,
			"carrier":      "顺丰速运",
		},
		http.StatusCreated,
		&shipment,
	)
	if shipment.Status != "pending_pickup" ||
		shipment.Carrier != "顺丰速运" ||
		shipment.TrackingNo == "" ||
		shipment.Receiver.Address != shippingAddress ||
		shipment.SubOrderID != subOrderID {
		t.Fatalf("created shipment = %+v", shipment)
	}
	requireInventoryAfterShipment(t, skuID, 8, 0)

	var replayed logisticshttp.ShipmentResponse
	app.doJSON(
		t,
		http.MethodPost,
		"/api/v1/merchant/shipments",
		map[string]any{"sub_order_id": subOrderID},
		http.StatusOK,
		&replayed,
	)
	if replayed.ShipmentNo != shipment.ShipmentNo {
		t.Fatalf(
			"replayed shipment = %s, want %s",
			replayed.ShipmentNo,
			shipment.ShipmentNo,
		)
	}
	requireInventoryAfterShipment(t, skuID, 8, 0)

	var buyerShipments logisticshttp.BuyerShipmentListResponse
	app.doJSON(
		t,
		http.MethodGet,
		fmt.Sprintf("/api/v1/shipments?order_id=%d", order.ID),
		nil,
		http.StatusOK,
		&buyerShipments,
	)
	if len(buyerShipments.Items) != 1 ||
		buyerShipments.Items[0].ShipmentNo != shipment.ShipmentNo {
		t.Fatalf("buyer shipments = %+v", buyerShipments)
	}

	var merchantShipments logisticshttp.ShipmentListResponse
	app.doJSON(
		t,
		http.MethodGet,
		"/api/v1/merchant/shipments?page=1&page_size=10",
		nil,
		http.StatusOK,
		&merchantShipments,
	)
	if merchantShipments.Total != 1 ||
		len(merchantShipments.Items) != 1 {
		t.Fatalf("merchant shipments = %+v", merchantShipments)
	}

	var providerShipmentNo string
	if err := testPool.QueryRow(
		context.Background(),
		`SELECT provider_shipment_no::text FROM shipments WHERE shipment_no = $1::uuid`,
		shipment.ShipmentNo,
	).Scan(&providerShipmentNo); err != nil {
		t.Fatalf("read provider shipment number: %v", err)
	}
	for range 4 {
		response, body = app.do(
			t,
			http.MethodPost,
			"/mocklogistics/api/v1/shipments/"+providerShipmentNo+"/advance",
			nil,
			"",
		)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("advance shipment status = %d, body = %s", response.StatusCode, body)
		}
	}
	response, body = app.do(
		t,
		http.MethodPost,
		"/mocklogistics/api/v1/shipments/"+providerShipmentNo+"/complete",
		nil,
		"",
	)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("complete shipment status = %d, body = %s", response.StatusCode, body)
	}

	var delivered logisticshttp.ShipmentResponse
	waitFor(t, 10*time.Second, 50*time.Millisecond, func() bool {
		app.doJSON(
			t,
			http.MethodGet,
			"/api/v1/shipments/"+shipment.ShipmentNo,
			nil,
			http.StatusOK,
			&delivered,
		)
		return delivered.Status == "delivered"
	})
	if delivered.DeliveredAt == nil || len(delivered.Events) < 6 {
		t.Fatalf("delivered shipment = %+v", delivered)
	}

	var completedOrder orderhttp.OrderResponse
	waitFor(t, 5*time.Second, 50*time.Millisecond, func() bool {
		app.doJSON(
			t,
			http.MethodGet,
			fmt.Sprintf("/api/v1/orders/%d", order.ID),
			nil,
			http.StatusOK,
			&completedOrder,
		)
		return completedOrder.Status == "completed" &&
			completedOrder.SubOrders[0].Status == "completed"
	})
}

func TestShipmentDispatchWorkerRecoversDeliveredShipment(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKUWithPrice(t, 0)
	app := startTestApp(t, buyerID)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         2,
		"receiver_name":    "Logistics Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Shanghai",
	}, http.StatusCreated, &order)

	if _, err := testPool.Exec(ctx, `ALTER TABLE shipments ADD CONSTRAINT reject_test_shipment CHECK (false)`); err != nil {
		t.Fatalf("reject test shipment inserts: %v", err)
	}
	const restoreInserts = `ALTER TABLE shipments DROP CONSTRAINT IF EXISTS reject_test_shipment`
	t.Cleanup(func() {
		if _, err := testPool.Exec(ctx, restoreInserts); err != nil {
			t.Errorf("restore shipment inserts: %v", err)
		}
	})
	const merchantShipmentsPath = "/api/v1/merchant/shipments"
	request := map[string]int{"sub_order_id": order.SubOrders[0].ID}
	app.doJSON(t, http.MethodPost, merchantShipmentsPath, request, http.StatusInternalServerError, nil)
	requireInventoryAfterShipment(t, skuID, 10, 2)

	var providerNo string
	if err := testMockLogisticsPool.QueryRow(ctx, `SELECT shipment_no::text
FROM mock_shipments WHERE status = 'pending_pickup'`).Scan(&providerNo); err != nil {
		t.Fatalf("load dispatched provider shipment: %v", err)
	}
	providerPath := "/mocklogistics/api/v1/shipments/" + providerNo
	for range 4 {
		app.doJSON(t, http.MethodPost, providerPath+"/advance", nil, http.StatusOK, nil)
	}
	app.doJSON(t, http.MethodPost, providerPath+"/complete", nil, http.StatusOK, nil)
	var dispatchedAt, deliveredAt time.Time
	if err := testMockLogisticsPool.QueryRow(ctx, `SELECT dispatched_at, delivered_at
FROM mock_shipments WHERE shipment_no = $1::uuid`, providerNo).Scan(&dispatchedAt, &deliveredAt); err != nil {
		t.Fatalf("load provider shipment timestamps: %v", err)
	}
	if _, err := testPool.Exec(ctx, restoreInserts); err != nil {
		t.Fatalf("restore shipment inserts: %v", err)
	}

	if _, err := testPool.Exec(ctx, `UPDATE shipment_dispatches SET next_attempt_at = now() WHERE sub_order_id = $1`, order.SubOrders[0].ID); err != nil {
		t.Fatalf("make shipment dispatch due: %v", err)
	}

	waitFor(t, 5*time.Second, 50*time.Millisecond, func() bool {
		var recovered bool
		if err := testPool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM shipments WHERE sub_order_id = $1)`, order.SubOrders[0].ID).Scan(&recovered); err != nil {
			t.Fatalf("read recovered shipment: %v", err)
		}
		return recovered
	})

	var replayed logisticshttp.ShipmentResponse
	app.doJSON(t, http.MethodPost, merchantShipmentsPath, request, http.StatusOK, &replayed)
	if replayed.Status != "delivered" ||
		!replayed.ShippedAt.Equal(dispatchedAt) ||
		replayed.DeliveredAt == nil ||
		!replayed.DeliveredAt.Equal(deliveredAt) || len(replayed.Events) != 6 {
		t.Fatalf("recovered shipment = %+v, want provider status, timestamps and events", replayed)
	}
	var pending int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM shipment_dispatches WHERE sub_order_id = $1`, order.SubOrders[0].ID).Scan(&pending); err != nil {
		t.Fatalf("read pending dispatch: %v", err)
	}
	if pending != 0 {
		t.Fatalf("pending dispatches = %d, want 0", pending)
	}
	requireInventoryAfterShipment(t, skuID, 8, 0)

	var completed orderhttp.OrderResponse
	orderPath := fmt.Sprintf("/api/v1/orders/%d", order.ID)
	app.doJSON(t, http.MethodGet, orderPath, nil, http.StatusOK, &completed)
	if completed.Status != "completed" || completed.SubOrders[0].Status != "completed" {
		t.Fatalf("recovered order = %+v, want completed", completed)
	}
}

func TestShipmentReconciliationRecoversUndeliveredCallbacks(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	buyerID := insertBuyer(t)
	skuID, _ := insertSellableSKUWithPrice(t, 0)
	app := startTestApp(t, buyerID)

	var order orderhttp.OrderResponse
	app.doJSON(t, http.MethodPost, "/api/v1/orders/direct", map[string]any{
		"checkout_key":     uuid.NewString(),
		"sku_id":           skuID,
		"quantity":         2,
		"receiver_name":    "Logistics Buyer",
		"receiver_phone":   "1234567890",
		"shipping_address": "Shanghai",
	}, http.StatusCreated, &order)

	var shipment logisticshttp.ShipmentResponse
	app.doJSON(t, http.MethodPost, "/api/v1/merchant/shipments",
		map[string]int{"sub_order_id": order.SubOrders[0].ID}, http.StatusCreated, &shipment)
	if _, err := testPool.Exec(ctx, `ALTER TABLE shipment_events ADD CONSTRAINT reject_later_callbacks CHECK (sequence <= 2) NOT VALID`); err != nil {
		t.Fatalf("reject later callbacks: %v", err)
	}
	const allowEvents = `ALTER TABLE shipment_events DROP CONSTRAINT IF EXISTS reject_later_callbacks`
	t.Cleanup(func() {
		if _, err := testPool.Exec(ctx, allowEvents); err != nil {
			t.Errorf("restore shipment events: %v", err)
		}
	})
	var providerNo string
	if err := testPool.QueryRow(ctx, `SELECT provider_shipment_no::text FROM shipments WHERE shipment_no = $1`, shipment.ShipmentNo).Scan(&providerNo); err != nil {
		t.Fatalf("read provider shipment: %v", err)
	}
	providerPath := "/mocklogistics/api/v1/shipments/" + providerNo
	for range 4 {
		app.doJSON(t, http.MethodPost, providerPath+"/advance", nil, http.StatusOK, nil)
	}
	app.doJSON(t, http.MethodPost, providerPath+"/complete", nil, http.StatusOK, nil)
	waitFor(t, 8*time.Second, 50*time.Millisecond, func() bool {
		var exhausted int
		if err := testMockLogisticsPool.QueryRow(ctx, `SELECT count(*) FROM mock_logistics_notifications WHERE status = 'exhausted'`).Scan(&exhausted); err != nil {
			t.Fatalf("check exhausted callbacks: %v", err)
		}
		return exhausted == 5
	})
	if _, err := testPool.Exec(ctx, allowEvents); err != nil {
		t.Fatalf("restore shipment events: %v", err)
	}
	if _, err := testPool.Exec(ctx, `UPDATE shipments SET reconciliation_next_at = now() WHERE shipment_no = $1`, shipment.ShipmentNo); err != nil {
		t.Fatalf("make reconciliation due: %v", err)
	}

	waitFor(t, 5*time.Second, 50*time.Millisecond, func() bool {
		var settled bool
		if err := testPool.QueryRow(ctx, `SELECT reconciliation_next_at IS NULL FROM shipments WHERE shipment_no = $1`, shipment.ShipmentNo).Scan(&settled); err != nil {
			t.Fatalf("check shipment reconciliation: %v", err)
		}
		return settled
	})
	app.doJSON(t, http.MethodGet, "/api/v1/shipments/"+shipment.ShipmentNo, nil, http.StatusOK, &shipment)
	if shipment.Status != "delivered" || len(shipment.Events) != 6 {
		t.Fatalf("reconciled shipment = %+v", shipment)
	}
	app.doJSON(t, http.MethodGet, fmt.Sprintf("/api/v1/orders/%d", order.ID), nil, http.StatusOK, &order)
	if order.Status != "completed" {
		t.Fatalf("reconciled order status = %q, want completed", order.Status)
	}
	requireInventoryAfterShipment(t, skuID, 8, 0)
}

func requireInventoryAfterShipment(
	t *testing.T,
	skuID int,
	wantTotal int,
	wantFrozen int,
) {
	t.Helper()

	var total, frozen int
	if err := testPool.QueryRow(
		context.Background(),
		`SELECT total_stock, frozen_stock FROM inventory_items WHERE sku_id = $1`,
		skuID,
	).Scan(&total, &frozen); err != nil {
		t.Fatalf("read inventory: %v", err)
	}
	if total != wantTotal || frozen != wantFrozen {
		t.Fatalf(
			"inventory = %d/%d, want %d/%d",
			total,
			frozen,
			wantTotal,
			wantFrozen,
		)
	}
}
