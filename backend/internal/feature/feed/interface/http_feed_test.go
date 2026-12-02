package interfaces_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	feedhttp "pinshaoshao/internal/feature/feed/interface"
	userhttp "pinshaoshao/internal/feature/user/interface"
	"strings"
	"testing"

	"pinshaoshao/internal/feature/feed/application"

	userdomain "pinshaoshao/internal/feature/user/domain"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

type stubFeedService struct {
	calls     int
	userID    int
	page      int
	pageSize  int
	productID int
	result    *application.FeedResult
	detail    *application.ProductDetail
	err       error
}

func (s *stubFeedService) List(
	_ context.Context,
	userID int,
	page int,
	pageSize int,
	_ int,
) (*application.FeedResult, error) {
	s.calls++
	s.userID = userID
	s.page = page
	s.pageSize = pageSize
	return s.result, s.err
}

func (s *stubFeedService) Get(
	_ context.Context,
	productID int,
) (*application.ProductDetail, error) {
	s.calls++
	s.productID = productID
	return s.detail, s.err
}

type stubFeedUserAuthenticator struct {
	user *userdomain.User
}

func (s stubFeedUserAuthenticator) Authenticate(
	context.Context,
	string,
) (*userdomain.User, error) {
	return s.user, nil
}

func newFeedRouter(feedController *feedhttp.FeedController) *gin.Engine {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	protected := r.Group("")
	protected.Use(userhttp.AuthMiddleware(stubFeedUserAuthenticator{
		user: &userdomain.User{
			ID:       7,
			Username: "alice01",
			Status:   userdomain.UserStatusActive,
		},
	}))
	protected.GET("/feed", feedController.List)
	protected.GET("/products/:productID", feedController.Get)
	return r
}

func TestFeedList(t *testing.T) {
	categoryName := "Food"
	feedService := &stubFeedService{
		result: &application.FeedResult{
			Items: []application.FeedItem{{
				ID:            1,
				ShopID:        2,
				ShopName:      "Example shop",
				Name:          "Coffee",
				Description:   "Roasted beans",
				CategoryName:  &categoryName,
				MinPriceCents: 1999,
				MaxPriceCents: 2999,
			}},
			Page:     2,
			PageSize: 10,
			Total:    25,
		},
	}
	feedController := feedhttp.NewFeedController(feedService)

	rec := doFeedRequest(
		newFeedRouter(feedController),
		http.MethodGet,
		"/feed?page=2&page_size=10",
	)
	requireFeedStatus(t, rec, http.StatusOK)
	if feedService.userID != 7 || feedService.page != 2 || feedService.pageSize != 10 {
		t.Fatalf(
			"service args = %d/%d/%d, want 7/2/10",
			feedService.userID,
			feedService.page,
			feedService.pageSize,
		)
	}

	var body feedhttp.FeedListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode feed response: %v", err)
	}
	if len(body.Items) != 1 || body.Items[0].Name != "Coffee" {
		t.Fatalf("items = %+v", body.Items)
	}
	if body.Items[0].MinPriceCents != 1999 ||
		body.Items[0].MaxPriceCents != 2999 {
		t.Fatalf("item = %+v", body.Items[0])
	}
	if strings.Contains(rec.Body.String(), "available_stock") {
		t.Fatalf("feed response exposes available stock: %s", rec.Body.String())
	}
	if body.Page != 2 || body.PageSize != 10 || body.Total != 25 || body.TotalPages != 3 {
		t.Fatalf("pagination = %+v", body)
	}
}

func TestFeedListRejectsInvalidQuery(t *testing.T) {
	tests := []string{
		"/feed?page=0",
		"/feed?page=1000001",
		"/feed?page_size=0",
		"/feed?page_size=51",
	}

	for _, path := range tests {
		t.Run(path, func(t *testing.T) {
			feedService := &stubFeedService{}
			feedController := feedhttp.NewFeedController(feedService)

			rec := doFeedRequest(newFeedRouter(feedController), http.MethodGet, path)

			requireFeedStatus(t, rec, http.StatusBadRequest)
			requireFeedError(t, rec, application.ErrInvalidFeedQuery)
			if feedService.calls != 0 {
				t.Fatalf("service calls = %d, want 0", feedService.calls)
			}
		})
	}
}

func TestFeedListMapsServiceErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantError  error
	}{
		{
			name:       "invalid query",
			err:        application.ErrInvalidFeedQuery,
			wantStatus: http.StatusBadRequest,
			wantError:  application.ErrInvalidFeedQuery,
		},
		{
			name:       "service failure",
			err:        errors.New("database is down"),
			wantStatus: http.StatusInternalServerError,
			wantError:  application.ErrInternalServer,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			feedService := &stubFeedService{err: tt.err}
			feedController := feedhttp.NewFeedController(feedService)

			rec := doFeedRequest(newFeedRouter(feedController), http.MethodGet, "/feed")

			requireFeedStatus(t, rec, tt.wantStatus)
			requireFeedError(t, rec, tt.wantError)
		})
	}
}

func doFeedRequest(r http.Handler, method string, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Authorization", "Bearer session-token")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func requireFeedStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()

	if rec.Code != want {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, want, rec.Body.String())
	}
}

func requireFeedError(t *testing.T, rec *httptest.ResponseRecorder, want error) {
	t.Helper()

	var body httpx.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode feed error: %v", err)
	}
	if body.Error != want.Error() {
		t.Fatalf("error = %q, want %q", body.Error, want.Error())
	}
}

func TestFeedGet(t *testing.T) {
	categoryName := "Food"
	feedService := &stubFeedService{
		detail: &application.ProductDetail{
			ID:           10,
			ShopID:       2,
			ShopName:     "Example shop",
			Name:         "Coffee",
			Description:  "Roasted beans",
			CategoryName: &categoryName,
			SKUs: []application.ProductSKU{
				{
					ID:             5,
					Specs:          map[string]string{"weight": "250g"},
					PriceCents:     1999,
					IsEnabled:      true,
					AvailableStock: 8,
				},
				{
					ID:             6,
					Specs:          map[string]string{"weight": "500g"},
					PriceCents:     3499,
					IsEnabled:      true,
					AvailableStock: 0,
				},
				{
					ID:             7,
					Specs:          map[string]string{"weight": "1kg"},
					PriceCents:     5999,
					IsEnabled:      false,
					AvailableStock: 5,
				},
			},
		},
	}
	feedController := feedhttp.NewFeedController(feedService)

	rec := doFeedRequest(
		newFeedRouter(feedController),
		http.MethodGet,
		"/products/10",
	)
	requireFeedStatus(t, rec, http.StatusOK)
	if feedService.productID != 10 {
		t.Fatalf("product id = %d, want 10", feedService.productID)
	}

	var body feedhttp.ProductDetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode product detail: %v", err)
	}
	if body.ID != 10 || body.Name != "Coffee" || body.CategoryName == nil {
		t.Fatalf("product detail = %+v", body)
	}
	if len(body.SKUs) != 3 {
		t.Fatalf("sku count = %d, want 3", len(body.SKUs))
	}
	if body.SKUs[0].Specs["weight"] != "250g" ||
		body.SKUs[0].PriceCents != 1999 ||
		!body.SKUs[0].InStock {
		t.Fatalf("first sku = %+v", body.SKUs[0])
	}
	if body.SKUs[1].InStock {
		t.Fatalf("second sku = %+v, want out of stock", body.SKUs[1])
	}
	if !body.SKUs[2].InStock || body.SKUs[2].IsEnabled {
		t.Fatalf("third sku = %+v, want disabled with stock", body.SKUs[2])
	}
	if strings.Contains(rec.Body.String(), "available_stock") {
		t.Fatalf(
			"product detail response exposes available stock: %s",
			rec.Body.String(),
		)
	}
}

func TestFeedGetRejectsInvalidID(t *testing.T) {
	for _, productID := range []string{"abc", "0", "-1"} {
		t.Run(productID, func(t *testing.T) {
			feedService := &stubFeedService{}
			feedController := feedhttp.NewFeedController(feedService)

			rec := doFeedRequest(
				newFeedRouter(feedController),
				http.MethodGet,
				"/products/"+productID,
			)

			requireFeedStatus(t, rec, http.StatusBadRequest)
			requireFeedError(t, rec, application.ErrInvalidProductID)
			if feedService.calls != 0 {
				t.Fatalf("service calls = %d, want 0", feedService.calls)
			}
		})
	}
}

func TestFeedGetMapsServiceErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantError  error
	}{
		{
			name:       "not found",
			err:        application.ErrProductNotFound,
			wantStatus: http.StatusNotFound,
			wantError:  application.ErrProductNotFound,
		},
		{
			name:       "service failure",
			err:        errors.New("database is down"),
			wantStatus: http.StatusInternalServerError,
			wantError:  application.ErrInternalServer,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			feedService := &stubFeedService{err: tt.err}
			feedController := feedhttp.NewFeedController(feedService)

			rec := doFeedRequest(
				newFeedRouter(feedController),
				http.MethodGet,
				"/products/10",
			)

			requireFeedStatus(t, rec, tt.wantStatus)
			requireFeedError(t, rec, tt.wantError)
		})
	}
}
