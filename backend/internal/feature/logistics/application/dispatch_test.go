package application

import (
	"context"
	"errors"
	"testing"

	"pinshaoshao/internal/feature/order/application/shippingport"
)

func TestShipmentDispatchWorkerRetriesOriginalRequest(t *testing.T) {
	ctx := context.Background()
	insertErr := errors.New("cannot insert shipment")
	repository := &fakeShipmentRepository{createErr: insertErr}
	orders := &fakeOrderLifecycle{target: &shippingport.Target{
		SubOrderID: 12,
		OrderID:    8,
		UserID:     3,
		ShopID:     4,
		Status:     "awaiting_shipment",
	}}
	gateway := &fakeShippingGateway{}
	service := NewShipmentService(repository, orders, noopTransactor{}, Config{
		Gateway:   gateway,
		NotifyURL: "http://example.com/api/v1/logistics/webhook",
	})
	if _, _, err := service.Ship(ctx, 4, 12, "Example Carrier"); !errors.Is(err, insertErr) {
		t.Fatalf("ship = %v, want insert failure", err)
	}
	firstRequest := gateway.request
	if repository.dispatch == nil || repository.dispatch.Request != firstRequest {
		t.Fatal("failed shipment did not retain its original dispatch request")
	}

	repository.createErr = nil
	worker := NewShipmentService(repository, orders, noopTransactor{}, Config{
		Gateway:   gateway,
		NotifyURL: "http://example.com/changed",
	})
	worker.ProcessDueDispatches(ctx, 2)
	if gateway.calls != 2 || gateway.request != firstRequest {
		t.Fatalf("gateway calls = %d, last request = %+v, want the original request replayed once", gateway.calls, gateway.request)
	}
	if repository.dispatch != nil || repository.createCalls != 2 {
		t.Fatalf("pending dispatch = %+v, create calls = %d, want completed after retry", repository.dispatch, repository.createCalls)
	}
}
