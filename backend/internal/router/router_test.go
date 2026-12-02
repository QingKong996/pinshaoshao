package router_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	adminhttp "pinshaoshao/internal/feature/admin/interface"
	shophttp "pinshaoshao/internal/feature/shop/interface"
	userhttp "pinshaoshao/internal/feature/user/interface"
	"slices"
	"strings"
	"testing"

	"pinshaoshao/internal/coordination/cancellation"
	"pinshaoshao/internal/database"
	addressmodule "pinshaoshao/internal/feature/address"
	adminmodule "pinshaoshao/internal/feature/admin"
	admindomain "pinshaoshao/internal/feature/admin/domain"

	cartmodule "pinshaoshao/internal/feature/cart"
	feedmodule "pinshaoshao/internal/feature/feed"
	inventorymodule "pinshaoshao/internal/feature/inventory"
	logisticsmodule "pinshaoshao/internal/feature/logistics"
	ordermodule "pinshaoshao/internal/feature/order"
	paymentmodule "pinshaoshao/internal/feature/payment"
	productmodule "pinshaoshao/internal/feature/product"
	shopmodule "pinshaoshao/internal/feature/shop"
	shopdomain "pinshaoshao/internal/feature/shop/domain"

	usermodule "pinshaoshao/internal/feature/user"
	userdomain "pinshaoshao/internal/feature/user/domain"

	"pinshaoshao/internal/http/httpx"
	mockauth "pinshaoshao/internal/mock/auth"
	mocklogisticsmodule "pinshaoshao/internal/mock/logistics"
	mockpaymentmodule "pinshaoshao/internal/mock/payment"
	"pinshaoshao/internal/outbox"
	"pinshaoshao/internal/router"

	"github.com/gin-gonic/gin"
)

type invalidUserSession struct{}

func (invalidUserSession) Authenticate(context.Context, string) (*userdomain.User, error) {
	return nil, userdomain.ErrInvalidSession
}

type invalidShopSession struct{}

func (invalidShopSession) Authenticate(context.Context, string) (*shopdomain.Shop, error) {
	return nil, shopdomain.ErrInvalidShopSession
}

type invalidAdminSession struct{}

func (invalidAdminSession) Authenticate(context.Context, string) (*admindomain.Admin, error) {
	return nil, admindomain.ErrInvalidSession
}

type routeCase struct {
	method      string
	pattern     string
	requestPath string
	public      bool
	publicCode  int
	authError   string
}

var routeCases = []routeCase{
	{method: http.MethodPost, pattern: "/api/v1/login", requestPath: "/api/v1/login", public: true},
	{method: http.MethodPost, pattern: "/api/v1/register", requestPath: "/api/v1/register", public: true},
	{method: http.MethodPost, pattern: "/api/v1/logout", requestPath: "/api/v1/logout", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/cart", requestPath: "/api/v1/cart", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/cart/items", requestPath: "/api/v1/cart/items", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPatch, pattern: "/api/v1/cart/items/:itemID", requestPath: "/api/v1/cart/items/1", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodDelete, pattern: "/api/v1/cart/items/:itemID", requestPath: "/api/v1/cart/items/1", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/addresses", requestPath: "/api/v1/addresses", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/addresses", requestPath: "/api/v1/addresses", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPut, pattern: "/api/v1/addresses/:addressID", requestPath: "/api/v1/addresses/1", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodDelete, pattern: "/api/v1/addresses/:addressID", requestPath: "/api/v1/addresses/1", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/addresses/:addressID/default", requestPath: "/api/v1/addresses/1/default", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/orders", requestPath: "/api/v1/orders", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/orders/direct", requestPath: "/api/v1/orders/direct", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/orders", requestPath: "/api/v1/orders", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/orders/:orderID", requestPath: "/api/v1/orders/1", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/orders/:orderID/payment", requestPath: "/api/v1/orders/1/payment", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/orders/:orderID/cancel", requestPath: "/api/v1/orders/1/cancel", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/orders", requestPath: "/api/v1/merchant/orders", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/orders/:subOrderID", requestPath: "/api/v1/merchant/orders/1", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/orders/:subOrderID/receiver", requestPath: "/api/v1/merchant/orders/1/receiver", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/payments", requestPath: "/api/v1/payments", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/payments/:paymentNo", requestPath: "/api/v1/payments/1", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/payments/:paymentNo/pay", requestPath: "/api/v1/payments/1/pay", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/payments/:paymentNo/close", requestPath: "/api/v1/payments/1/close", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/payment/webhook", requestPath: "/api/v1/payment/webhook", public: true, publicCode: http.StatusUnauthorized},
	{method: http.MethodGet, pattern: "/api/v1/shipments", requestPath: "/api/v1/shipments", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/shipments/:shipmentNo", requestPath: "/api/v1/shipments/1", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/logistics/webhook", requestPath: "/api/v1/logistics/webhook", public: true, publicCode: http.StatusUnauthorized},
	{method: http.MethodPost, pattern: "/api/v1/merchant/shipments", requestPath: "/api/v1/merchant/shipments", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/shipments", requestPath: "/api/v1/merchant/shipments", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/shipments/:shipmentNo", requestPath: "/api/v1/merchant/shipments/1", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/feed", requestPath: "/api/v1/feed", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/products/:productID", requestPath: "/api/v1/products/1", authError: userdomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/merchant/login", requestPath: "/api/v1/merchant/login", public: true},
	{method: http.MethodPost, pattern: "/api/v1/merchant/register", requestPath: "/api/v1/merchant/register", public: true},
	{method: http.MethodPost, pattern: "/api/v1/merchant/logout", requestPath: "/api/v1/merchant/logout", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/shop", requestPath: "/api/v1/merchant/shop", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPatch, pattern: "/api/v1/merchant/shop", requestPath: "/api/v1/merchant/shop", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/categories", requestPath: "/api/v1/merchant/categories", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/merchant/categories", requestPath: "/api/v1/merchant/categories", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPatch, pattern: "/api/v1/merchant/categories/:categoryID", requestPath: "/api/v1/merchant/categories/1", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodDelete, pattern: "/api/v1/merchant/categories/:categoryID", requestPath: "/api/v1/merchant/categories/1", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/products", requestPath: "/api/v1/merchant/products", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/merchant/products", requestPath: "/api/v1/merchant/products", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/products/:productID", requestPath: "/api/v1/merchant/products/1", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPatch, pattern: "/api/v1/merchant/products/:productID", requestPath: "/api/v1/merchant/products/1", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPatch, pattern: "/api/v1/merchant/products/:productID/status", requestPath: "/api/v1/merchant/products/1/status", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodDelete, pattern: "/api/v1/merchant/products/:productID", requestPath: "/api/v1/merchant/products/1", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/products/:productID/skus", requestPath: "/api/v1/merchant/products/1/skus", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/merchant/products/:productID/skus", requestPath: "/api/v1/merchant/products/1/skus", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPatch, pattern: "/api/v1/merchant/products/:productID/skus/:skuID", requestPath: "/api/v1/merchant/products/1/skus/2", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodDelete, pattern: "/api/v1/merchant/products/:productID/skus/:skuID", requestPath: "/api/v1/merchant/products/1/skus/2", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/inventory", requestPath: "/api/v1/merchant/inventory", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPatch, pattern: "/api/v1/merchant/inventory/:skuID", requestPath: "/api/v1/merchant/inventory/2", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/merchant/dashboard", requestPath: "/api/v1/merchant/dashboard", authError: shopdomain.ErrInvalidShopSession.Error()},
	{method: http.MethodPost, pattern: "/api/v1/admin/login", requestPath: "/api/v1/admin/login", public: true},
	{method: http.MethodPost, pattern: "/api/v1/admin/logout", requestPath: "/api/v1/admin/logout", authError: admindomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/admin/users", requestPath: "/api/v1/admin/users", authError: admindomain.ErrInvalidSession.Error()},
	{method: http.MethodPatch, pattern: "/api/v1/admin/users/:userID/status", requestPath: "/api/v1/admin/users/1/status", authError: admindomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/admin/shops", requestPath: "/api/v1/admin/shops", authError: admindomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/admin/shops/:shopID", requestPath: "/api/v1/admin/shops/1", authError: admindomain.ErrInvalidSession.Error()},
	{method: http.MethodPatch, pattern: "/api/v1/admin/shops/:shopID/status", requestPath: "/api/v1/admin/shops/1/status", authError: admindomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/admin/shops/:shopID/categories", requestPath: "/api/v1/admin/shops/1/categories", authError: admindomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/admin/shops/:shopID/products", requestPath: "/api/v1/admin/shops/1/products", authError: admindomain.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/api/v1/admin/shops/:shopID/inventory", requestPath: "/api/v1/admin/shops/1/inventory", authError: admindomain.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mockpay/api/v1/auth/login", requestPath: "/mockpay/api/v1/auth/login", public: true},
	{method: http.MethodPost, pattern: "/mockpay/api/v1/auth/logout", requestPath: "/mockpay/api/v1/auth/logout", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mockpay/api/v1/payments", requestPath: "/mockpay/api/v1/payments", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/mockpay/api/v1/payments/by-merchant-order/:merchantOrderNo", requestPath: "/mockpay/api/v1/payments/by-merchant-order/1", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/mockpay/api/v1/payments/:paymentNo", requestPath: "/mockpay/api/v1/payments/1", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mockpay/api/v1/payments/:paymentNo/close", requestPath: "/mockpay/api/v1/payments/1/close", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mockpay/api/v1/payments/:paymentNo/refunds", requestPath: "/mockpay/api/v1/payments/1/refunds", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/mockpay/api/v1/payments/:paymentNo/notifications", requestPath: "/mockpay/api/v1/payments/1/notifications", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mockpay/api/v1/payments/:paymentNo/notifications/retry", requestPath: "/mockpay/api/v1/payments/1/notifications/retry", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/mockpay/checkout/:paymentNo", requestPath: "/mockpay/checkout/1"},
	{method: http.MethodPost, pattern: "/mockpay/checkout/:paymentNo/pay", requestPath: "/mockpay/checkout/1/pay"},
	{method: http.MethodPost, pattern: "/mockpay/checkout/:paymentNo/close", requestPath: "/mockpay/checkout/1/close"},
	{method: http.MethodPost, pattern: "/mocklogistics/api/v1/auth/login", requestPath: "/mocklogistics/api/v1/auth/login", public: true},
	{method: http.MethodPost, pattern: "/mocklogistics/api/v1/auth/logout", requestPath: "/mocklogistics/api/v1/auth/logout", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mocklogistics/api/v1/shipments", requestPath: "/mocklogistics/api/v1/shipments", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/mocklogistics/api/v1/shipments/:shipmentNo", requestPath: "/mocklogistics/api/v1/shipments/1", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mocklogistics/api/v1/shipments/:shipmentNo/outbound", requestPath: "/mocklogistics/api/v1/shipments/1/outbound", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mocklogistics/api/v1/shipments/:shipmentNo/advance", requestPath: "/mocklogistics/api/v1/shipments/1/advance", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mocklogistics/api/v1/shipments/:shipmentNo/complete", requestPath: "/mocklogistics/api/v1/shipments/1/complete", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodGet, pattern: "/mocklogistics/api/v1/shipments/:shipmentNo/notifications", requestPath: "/mocklogistics/api/v1/shipments/1/notifications", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mocklogistics/api/v1/shipments/:shipmentNo/notifications/:notificationID/retry", requestPath: "/mocklogistics/api/v1/shipments/1/notifications/2/retry", authError: mockauth.ErrInvalidSession.Error()},
	{method: http.MethodPost, pattern: "/mocklogistics/webhook", requestPath: "/mocklogistics/webhook", public: true, publicCode: http.StatusNoContent},
}

func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	inventoryModule := inventorymodule.NewModule(nil)
	cartModule := cartmodule.NewModule(nil)
	productModule := productmodule.NewModule(nil, inventoryModule.Lifecycle())
	orderModule := ordermodule.NewModule(
		nil,
		cartModule.Checkout(),
		productModule.Catalog(),
		inventoryModule.Reservation(),
	)
	paymentModule, err := paymentmodule.NewModule(
		nil,
		orderModule.PaymentLifecycle(),
		paymentmodule.Config{
			GatewayBaseURL:  "http://localhost:8080",
			WebhookSecret:   strings.Repeat("s", 32),
			NotifyURL:       "http://localhost:8080/api/v1/payment/webhook",
			GatewayUsername: "mockpay-test",
			GatewayPassword: "mockpay-test-password",
		},
		outbox.NewWriter(nil),
	)
	if err != nil {
		t.Fatalf("create payment module: %v", err)
	}
	cancellationService := cancellation.NewService(
		orderModule.CancellationOrderPort(),
		inventoryModule.CancellationReservation(),
		paymentModule.PaymentCloser(),
		paymentModule.PaymentProviderCloser(),
		database.NewTransactor(nil),
	)
	orderModule.SetCancellation(cancellationService)
	paymentModule.SetOrderLifecycle(cancellationService)
	logisticsModule, err := logisticsmodule.NewModule(
		nil,
		orderModule.ShippingLifecycle(),
		logisticsmodule.Config{
			GatewayBaseURL:  "http://localhost:8080",
			WebhookSecret:   strings.Repeat("s", 32),
			NotifyURL:       "http://localhost:8080/api/v1/logistics/webhook",
			GatewayUsername: "mocklogistics-test",
			GatewayPassword: "mocklogistics-test-password",
		},
	)
	if err != nil {
		t.Fatalf("create logistics module: %v", err)
	}
	mockPaymentModule, err := mockpaymentmodule.NewModule(nil, mockpaymentmodule.Config{
		WebhookSecret:     strings.Repeat("s", 32),
		NotifyAllowedURLs: "http://localhost:8080/api/v1/payment/webhook",
		Auth: mockauth.Config{
			Username: "mockpay-test",
			Password: "mockpay-test-password",
		},
	})
	if err != nil {
		t.Fatalf("create mock payment module: %v", err)
	}
	mockLogisticsModule, err := mocklogisticsmodule.NewModule(nil, mocklogisticsmodule.Config{
		WebhookSecret:     strings.Repeat("s", 32),
		NotifyAllowedURLs: "http://localhost:8080/api/v1/logistics/webhook",
		Auth: mockauth.Config{
			Username: "mocklogistics-test",
			Password: "mocklogistics-test-password",
		},
	})
	if err != nil {
		t.Fatalf("create mock logistics module: %v", err)
	}
	r := gin.New()
	router.Register(r, router.Modules{
		User:              usermodule.NewModule(nil),
		Shop:              shopmodule.NewModule(nil),
		Product:           productModule,
		Inventory:         inventoryModule,
		Cart:              cartmodule.NewModule(nil),
		Address:           addressmodule.NewModule(nil),
		Feed:              feedmodule.NewModule(nil),
		Order:             orderModule,
		Payment:           paymentModule,
		Logistics:         logisticsModule,
		Admin:             adminmodule.NewModule(nil, nil, nil),
		MockPayment:       mockPaymentModule,
		MockLogistics:     mockLogisticsModule,
		UserAuth:          userhttp.AuthMiddleware(invalidUserSession{}),
		ShopAuth:          shophttp.AuthMiddleware(invalidShopSession{}),
		AdminAuth:         adminhttp.AuthMiddleware(invalidAdminSession{}),
		MockPaymentAuth:   invalidMockSessionMiddleware(),
		MockLogisticsAuth: invalidMockSessionMiddleware(),
	})
	return r
}

func invalidMockSessionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("WWW-Authenticate", "Bearer")
		c.AbortWithStatusJSON(http.StatusUnauthorized, httpx.ErrorResponse{
			Error: mockauth.ErrInvalidSession.Error(),
		})
	}
}

func TestRegisteredRoutes(t *testing.T) {
	r := newTestRouter(t)
	got := make([]string, 0, len(r.Routes()))
	for _, route := range r.Routes() {
		got = append(got, route.Method+" "+route.Path)
	}

	want := make([]string, 0, len(routeCases))
	for _, route := range routeCases {
		want = append(want, route.method+" "+route.pattern)
	}
	slices.Sort(got)
	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}
}

func TestPublicAPIRouteSet(t *testing.T) {
	for _, route := range routeCases {
		if !strings.HasPrefix(route.pattern, "/api/") {
			continue
		}
		if got := router.IsPublicAPI(route.method, route.pattern); got != route.public {
			t.Errorf(
				"IsPublicAPI(%s, %s) = %v, want %v",
				route.method,
				route.pattern,
				got,
				route.public,
			)
		}
	}
}

func TestWebhookRoutesUseWebhookLimit(t *testing.T) {
	if !router.IsWebhookAPI(http.MethodPost, "/api/v1/payment/webhook") {
		t.Fatal("payment webhook must use the webhook rate limit")
	}
	if !router.IsWebhookAPI(http.MethodPost, "/api/v1/logistics/webhook") {
		t.Fatal("logistics webhook must use the webhook rate limit")
	}
	if router.IsWebhookAPI(http.MethodPost, "/api/v1/login") {
		t.Fatal("login must not use the webhook rate limit")
	}
}

func TestAuthenticationRoutesArePublic(t *testing.T) {
	r := newTestRouter(t)

	for _, route := range routeCases {
		if !route.public {
			continue
		}
		t.Run(route.pattern, func(t *testing.T) {
			rec := doRouterRequest(r, route.method, route.requestPath, "", `{bad`)

			want := route.publicCode
			if want == 0 {
				want = http.StatusBadRequest
			}
			if rec.Code != want {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, want, rec.Body.String())
			}
			if route.publicCode != 0 {
				return
			}
			requireRouterError(t, rec, httpx.InvalidJSONMessage)
		})
	}
}

func TestProtectedRoutesRejectInvalidSessions(t *testing.T) {
	r := newTestRouter(t)

	for _, route := range routeCases {
		if route.authError == "" {
			continue
		}
		t.Run(route.method+" "+route.pattern, func(t *testing.T) {
			rec := doRouterRequest(r, route.method, route.requestPath, "Bearer invalid-token", "")

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Fatalf("WWW-Authenticate = %q, want Bearer", got)
			}
			requireRouterError(t, rec, route.authError)
		})
	}
}

func TestMockLoginRoutesRejectRemoteClients(t *testing.T) {
	router := newTestRouter(t)
	for _, path := range []string{"/mockpay/api/v1/auth/login", "/mocklogistics/api/v1/auth/login"} {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{bad`))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
			}
		})
	}
}

func doRouterRequest(r http.Handler, method, path, authorization, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:1234"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func requireRouterError(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()

	var body httpx.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body.Error != want {
		t.Fatalf("error = %q, want %q", body.Error, want)
	}
}
