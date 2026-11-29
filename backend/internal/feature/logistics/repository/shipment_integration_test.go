//go:build integration

package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"pinshaoshao/internal/feature/logistics/apperr"
	"pinshaoshao/internal/feature/logistics/model"
	logisticsrepository "pinshaoshao/internal/feature/logistics/repository"

	"github.com/google/uuid"
)

func TestShipmentRepositoryPersistsAndReadsShipments(t *testing.T) {
	ctx := context.Background()
	resetDatabase(t)
	seed := insertShippableSubOrder(t)
	repository := logisticsrepository.NewShipmentRepository(testPool)

	shippedAt := time.Now().UTC().Truncate(time.Microsecond)
	shipment := &model.Shipment{
		ShipmentNo:         uuid.NewString(),
		SubOrderID:         seed.subOrderID,
		OrderID:            seed.orderID,
		UserID:             seed.userID,
		ShopID:             seed.shopID,
		Provider:           model.ProviderMockLogistics,
		ProviderShipmentNo: uuid.NewString(),
		ProviderTrackingNo: "SF123456789",
		Carrier:            "顺丰速运",
		Status:             model.StatusPendingPickup,
		ItemSummary:        "Keyboard x2",
		ReceiverName:       "Receiver",
		ReceiverPhone:      "1234567890",
		ReceiverAddress:    "Hangzhou",
		OriginCity:         "Shanghai",
		DestinationCity:    "Hangzhou",
		CurrentLocation:    "Shanghai merchant warehouse",
		ShippedAt:          shippedAt,
	}
	created, isNew, err := repository.Create(ctx, testPool, shipment)
	if err != nil {
		t.Fatalf("create shipment: %v", err)
	}
	if !isNew || created.Carrier != "顺丰速运" {
		t.Fatalf("created shipment = %+v, isNew = %v", created, isNew)
	}

	stored, found, err := repository.GetBySubOrder(ctx, seed.shopID, seed.subOrderID)
	if err != nil {
		t.Fatalf("get shipment: %v", err)
	}
	if !found || stored.ShipmentNo != created.ShipmentNo {
		t.Fatalf("stored shipment = %+v, found = %v", stored, found)
	}

	replayed, replayedIsNew, err := repository.Create(ctx, testPool, &model.Shipment{
		ShipmentNo:         uuid.NewString(),
		SubOrderID:         seed.subOrderID,
		OrderID:            seed.orderID,
		UserID:             seed.userID,
		ShopID:             seed.shopID,
		Provider:           model.ProviderMockLogistics,
		ProviderShipmentNo: uuid.NewString(),
		ProviderTrackingNo: "OTHER123",
		Carrier:            "Other carrier",
		Status:             model.StatusPendingPickup,
		ItemSummary:        "Keyboard x2",
		ReceiverName:       "Receiver",
		ReceiverPhone:      "1234567890",
		ReceiverAddress:    "Hangzhou",
		ShippedAt:          shippedAt,
	})
	if err != nil {
		t.Fatalf("replay shipment: %v", err)
	}
	if replayedIsNew || replayed.ShipmentNo != created.ShipmentNo {
		t.Fatalf("replayed shipment = %+v, isNew = %v", replayed, replayedIsNew)
	}
}

func TestShipmentRepositoryPersistsEvents(t *testing.T) {
	ctx := context.Background()
	resetDatabase(t)
	seed := insertShippableSubOrder(t)
	repository := logisticsrepository.NewShipmentRepository(testPool)

	created, _, err := repository.Create(ctx, testPool, &model.Shipment{
		ShipmentNo:         uuid.NewString(),
		SubOrderID:         seed.subOrderID,
		OrderID:            seed.orderID,
		UserID:             seed.userID,
		ShopID:             seed.shopID,
		Provider:           model.ProviderMockLogistics,
		ProviderShipmentNo: uuid.NewString(),
		ProviderTrackingNo: "SF123456789",
		Carrier:            "顺丰速运",
		Status:             model.StatusPendingPickup,
		ItemSummary:        "Keyboard x2",
		ReceiverName:       "Receiver",
		ReceiverPhone:      "1234567890",
		ReceiverAddress:    "Hangzhou",
		ShippedAt:          time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("create shipment: %v", err)
	}

	deliveredAt := time.Now().UTC().Truncate(time.Microsecond)
	callback := model.Callback{
		EventID:            uuid.NewString(),
		EventType:          model.EventTypeShipmentDelivered,
		ShipmentNo:         created.ShipmentNo,
		ProviderShipmentNo: created.ProviderShipmentNo,
		ProviderTrackingNo: created.ProviderTrackingNo,
		Status:             model.StatusDelivered,
		Sequence:           7,
		Description:        "Delivered",
		Location:           "Hangzhou",
		OccurredAt:         deliveredAt,
	}
	created.Status = model.StatusDelivered
	created.CurrentLocation = callback.Location
	created.DeliveredAt = &deliveredAt
	created.UpdatedAt = deliveredAt
	delivered, err := repository.ApplyEvent(ctx, testPool, created, callback)
	if err != nil {
		t.Fatalf("apply event: %v", err)
	}
	if delivered.Status != model.StatusDelivered || len(delivered.Events) != 1 {
		t.Fatalf("delivered shipment = %+v", delivered)
	}

	shipmentID, found, err := repository.FindEventShipment(ctx, testPool, callback.EventID)
	if err != nil {
		t.Fatalf("find event shipment: %v", err)
	}
	if !found || shipmentID != created.ID {
		t.Fatalf("event shipment ID = %d, found = %v", shipmentID, found)
	}

	_, err = repository.ApplyEvent(ctx, testPool, created, model.Callback{
		EventID:            uuid.NewString(),
		EventType:          model.EventTypeShipmentDelivered,
		ShipmentNo:         created.ShipmentNo,
		ProviderShipmentNo: created.ProviderShipmentNo,
		ProviderTrackingNo: created.ProviderTrackingNo,
		Status:             model.StatusDelivered,
		Sequence:           7,
		Description:        "Conflicting event",
		Location:           "Hangzhou",
		OccurredAt:         deliveredAt,
	})
	if !errors.Is(err, apperr.ErrShipmentConflict) {
		t.Fatalf("event sequence conflict = %v, want conflict", err)
	}

	buyerShipments, err := repository.ListForBuyerOrder(ctx, seed.userID, seed.orderID)
	if err != nil {
		t.Fatalf("list buyer shipments: %v", err)
	}
	if len(buyerShipments) != 1 || buyerShipments[0].Status != model.StatusDelivered {
		t.Fatalf("buyer shipments = %+v", buyerShipments)
	}
}

type shippableSubOrder struct {
	userID     int
	shopID     int
	orderID    int
	subOrderID int
}

func insertShippableSubOrder(t *testing.T) shippableSubOrder {
	t.Helper()
	ctx := context.Background()

	var seed shippableSubOrder
	if err := testPool.QueryRow(ctx, `INSERT INTO users (username, password_hash, email)
VALUES ('logistics-buyer', 'hash', 'logistics-buyer@example.com')
RETURNING id`).Scan(&seed.userID); err != nil {
		t.Fatalf("insert buyer: %v", err)
	}
	if err := testPool.QueryRow(ctx, `INSERT INTO shops (username, password_hash, email, name)
VALUES ('logistics-shop', 'hash', 'logistics-shop@example.com', 'Logistics Shop')
RETURNING id`).Scan(&seed.shopID); err != nil {
		t.Fatalf("insert shop: %v", err)
	}
	if err := testPool.QueryRow(ctx, `INSERT INTO orders
    (user_id, checkout_key, request_hash, status, total_amount_cents,
     receiver_name, receiver_phone, shipping_address, paid_at)
VALUES ($1, $2::uuid, $3, 'paid', 3998, 'Receiver', '1234567890', 'Hangzhou', now())
RETURNING id`,
		seed.userID,
		uuid.NewString(),
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	).Scan(&seed.orderID); err != nil {
		t.Fatalf("insert order: %v", err)
	}
	if err := testPool.QueryRow(ctx, `INSERT INTO sub_orders
    (order_id, shop_id, shop_name, status, total_amount_cents)
VALUES ($1, $2, 'Logistics Shop', 'awaiting_shipment', 3998)
RETURNING id`, seed.orderID, seed.shopID).Scan(&seed.subOrderID); err != nil {
		t.Fatalf("insert sub-order: %v", err)
	}
	return seed
}
