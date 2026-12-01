package interfaces_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"pinshaoshao/internal/feature/order/application"
	orderhttp "pinshaoshao/internal/feature/order/interface"
	shophttp "pinshaoshao/internal/feature/shop/interface"
	"testing"
	"time"

	"pinshaoshao/internal/feature/order/domain"

	shopdomain "pinshaoshao/internal/feature/shop/domain"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
)

type stubShopAuthenticator struct {
	shop *shopdomain.Shop
}

func (s stubShopAuthenticator) Authenticate(context.Context, string) (*shopdomain.Shop, error) {
	return s.shop, nil
}

func newMerchantOrderRouter(t *testing.T, orderController *orderhttp.OrderController, shop *shopdomain.Shop) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)

	r := gin.New()
	protected := r.Group("/merchant")
	protected.Use(shophttp.AuthMiddleware(stubShopAuthenticator{shop: shop}))
	protected.GET("/orders", orderController.ListMerchant)
	protected.GET("/orders/:subOrderID", orderController.GetMerchant)
	protected.GET("/orders/:subOrderID/receiver", orderController.GetMerchantReceiver)
	return r
}

func TestMerchantOrderList(t *testing.T) {
	shop := &shopdomain.Shop{ID: 9, Username: "shop01", Status: shopdomain.ShopStatusActive}
	paidAt := time.Date(2026, time.November, 20, 12, 5, 0, 0, time.UTC)

	t.Run("lists merchant orders", func(t *testing.T) {
		orderController, orderService := newTestOrderController(t)
		orderService.EXPECT().
			ListMerchant(gomock.Any(), shop.ID, application.MerchantOrderListFilter{
				Status:   domain.SubOrderStatusAwaitingShipment,
				Page:     2,
				PageSize: 5,
			}).
			Return(&application.MerchantOrderListResult{
				Orders: []application.MerchantOrderSummary{
					{
						ID:               4,
						OrderID:          12,
						Status:           domain.SubOrderStatusAwaitingShipment,
						TotalAmountCents: 3998,
						ItemCount:        2,
						PaidAt:           &paidAt,
						CreatedAt:        paidAt.Add(-time.Minute),
					},
				},
				Page:     2,
				PageSize: 5,
				Total:    6,
			}, nil)

		rec := doRequest(
			newMerchantOrderRouter(t, orderController, shop),
			http.MethodGet,
			"/merchant/orders?page=2&page_size=5&status=awaiting_shipment",
			"Bearer session-token",
			"",
		)
		requireOrderStatus(t, rec, http.StatusOK)

		var body orderhttp.MerchantOrderListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode merchant order list: %v", err)
		}
		if len(body.Items) != 1 ||
			body.Items[0].ID != 4 ||
			body.Items[0].OrderID != 12 ||
			body.Items[0].ItemCount != 2 ||
			body.TotalPages != 2 {
			t.Fatalf("merchant orders = %+v", body)
		}
	})

	t.Run("rejects invalid status", func(t *testing.T) {
		orderController, _ := newTestOrderController(t)
		rec := doRequest(
			newMerchantOrderRouter(t, orderController, shop),
			http.MethodGet,
			"/merchant/orders?status=unknown",
			"Bearer session-token",
			"",
		)
		requireOrderStatus(t, rec, http.StatusBadRequest)
		requireOrderError(t, rec, domain.ErrInvalidOrderList)
	})
}

func TestMerchantOrderDetail(t *testing.T) {
	shop := &shopdomain.Shop{ID: 9, Username: "shop01", Status: shopdomain.ShopStatusActive}
	paidAt := time.Date(2026, time.November, 20, 12, 5, 0, 0, time.UTC)

	t.Run("returns an owned sub-order", func(t *testing.T) {
		orderController, orderService := newTestOrderController(t)
		orderService.EXPECT().
			GetMerchant(gomock.Any(), shop.ID, 4).
			Return(&application.MerchantOrderDetail{
				ID:               4,
				OrderID:          12,
				Status:           domain.SubOrderStatusAwaitingShipment,
				TotalAmountCents: 3998,
				ItemCount:        2,
				PaidAt:           &paidAt,
				CreatedAt:        paidAt.Add(-time.Minute),
				UpdatedAt:        paidAt,
				Items: []domain.OrderItem{
					{
						ID:              8,
						ProductID:       10,
						SKUID:           5,
						ProductName:     "T-shirt",
						Specs:           map[string]string{"color": "black"},
						UnitPriceCents:  1999,
						Quantity:        2,
						LineAmountCents: 3998,
					},
				},
			}, nil)

		rec := doRequest(
			newMerchantOrderRouter(t, orderController, shop),
			http.MethodGet,
			"/merchant/orders/4",
			"Bearer session-token",
			"",
		)
		requireOrderStatus(t, rec, http.StatusOK)

		var body orderhttp.MerchantOrderDetailResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode merchant order detail: %v", err)
		}
		if body.ID != 4 ||
			body.OrderID != 12 ||
			body.ItemCount != 2 ||
			body.Status != "awaiting_shipment" ||
			len(body.Items) != 1 ||
			body.Items[0].ProductName != "T-shirt" {
			t.Fatalf("merchant order detail = %+v", body)
		}
	})

	t.Run("rejects an invalid id", func(t *testing.T) {
		orderController, _ := newTestOrderController(t)
		rec := doRequest(
			newMerchantOrderRouter(t, orderController, shop),
			http.MethodGet,
			"/merchant/orders/0",
			"Bearer session-token",
			"",
		)
		requireOrderStatus(t, rec, http.StatusBadRequest)
		requireOrderError(t, rec, domain.ErrInvalidOrderID)
	})

	t.Run("returns not found for another shop's order", func(t *testing.T) {
		orderController, orderService := newTestOrderController(t)
		orderService.EXPECT().
			GetMerchant(gomock.Any(), shop.ID, 4).
			Return(nil, domain.ErrOrderNotFound)

		rec := doRequest(
			newMerchantOrderRouter(t, orderController, shop),
			http.MethodGet,
			"/merchant/orders/4",
			"Bearer session-token",
			"",
		)
		requireOrderStatus(t, rec, http.StatusNotFound)
		requireOrderError(t, rec, domain.ErrOrderNotFound)
	})
}

func TestMerchantOrderReceiver(t *testing.T) {
	shop := &shopdomain.Shop{ID: 9, Username: "shop01", Status: shopdomain.ShopStatusActive}

	t.Run("returns the receiver", func(t *testing.T) {
		orderController, orderService := newTestOrderController(t)
		orderService.EXPECT().
			GetMerchantReceiver(gomock.Any(), shop.ID, 4).
			Return(&application.MerchantOrderReceiver{
				ReceiverName:    "Alice",
				ReceiverPhone:   "1234567890",
				ShippingAddress: "Shanghai",
			}, nil)

		rec := doRequest(
			newMerchantOrderRouter(t, orderController, shop),
			http.MethodGet,
			"/merchant/orders/4/receiver",
			"Bearer session-token",
			"",
		)
		requireOrderStatus(t, rec, http.StatusOK)

		var body orderhttp.MerchantOrderReceiverResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode merchant receiver: %v", err)
		}
		if body.ReceiverName != "Alice" ||
			body.ReceiverPhone != "1234567890" ||
			body.ShippingAddress != "Shanghai" {
			t.Fatalf("receiver = %+v", body)
		}
	})

	t.Run("rejects an invalid id", func(t *testing.T) {
		orderController, _ := newTestOrderController(t)
		rec := doRequest(
			newMerchantOrderRouter(t, orderController, shop),
			http.MethodGet,
			"/merchant/orders/0/receiver",
			"Bearer session-token",
			"",
		)
		requireOrderStatus(t, rec, http.StatusBadRequest)
		requireOrderError(t, rec, domain.ErrInvalidOrderID)
	})

	t.Run("rejects an unavailable receiver", func(t *testing.T) {
		orderController, orderService := newTestOrderController(t)
		orderService.EXPECT().
			GetMerchantReceiver(gomock.Any(), shop.ID, 4).
			Return(nil, fmt.Errorf("service: %w", domain.ErrReceiverUnavailable))

		rec := doRequest(
			newMerchantOrderRouter(t, orderController, shop),
			http.MethodGet,
			"/merchant/orders/4/receiver",
			"Bearer session-token",
			"",
		)
		requireOrderStatus(t, rec, http.StatusConflict)
		requireOrderError(t, rec, domain.ErrReceiverUnavailable)
	})

	t.Run("returns not found for another shop's order", func(t *testing.T) {
		orderController, orderService := newTestOrderController(t)
		orderService.EXPECT().
			GetMerchantReceiver(gomock.Any(), shop.ID, 4).
			Return(nil, domain.ErrOrderNotFound)

		rec := doRequest(
			newMerchantOrderRouter(t, orderController, shop),
			http.MethodGet,
			"/merchant/orders/4/receiver",
			"Bearer session-token",
			"",
		)
		requireOrderStatus(t, rec, http.StatusNotFound)
		requireOrderError(t, rec, domain.ErrOrderNotFound)
	})
}
