//go:build integration

package e2e_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	adminmodule "pinshaoshao/internal/feature/admin"
	adminhttp "pinshaoshao/internal/feature/admin/interface"
	shopmodule "pinshaoshao/internal/feature/shop"
	usermodule "pinshaoshao/internal/feature/user"
	"pinshaoshao/internal/http/httpx"
	"pinshaoshao/internal/security"

	"github.com/gin-gonic/gin"
)

func TestAdminDirectoryAndAccountStatus(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	buyerID := insertBuyer(t)
	skuID, price := insertSellableSKU(t)

	const password = "local-test-password-over-twenty"
	hash, err := security.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testPool.Exec(ctx, `INSERT INTO admins (username, password_hash) VALUES ('e2e-admin', $1)`, hash); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := testPool.Exec(ctx, `DELETE FROM admins WHERE username = 'e2e-admin'`); err != nil {
			t.Error(err)
		}
	})

	module := adminmodule.NewModule(testPool, usermodule.NewModule(testPool).AdminStatusManager(), shopmodule.NewModule(testPool).AdminStatusManager())
	engine := gin.New()
	module.Register(engine, module.AuthMiddleware())
	var session httpx.TokenResponse
	request := func(method, path, body string, status int, result any) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/admin"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if session.Token != "" {
			req.Header.Set("Authorization", "Bearer "+session.Token)
		}
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		if result != nil {
			if err := json.Unmarshal(response.Body.Bytes(), result); err != nil {
				t.Fatalf("decode %s: %v", path, err)
			}
		}
	}
	request(http.MethodPost, "/login", fmt.Sprintf(`{"username":"e2e-admin","password":%q}`, password), http.StatusOK, &session)

	var users httpx.PageResponse[adminhttp.UserResponse]
	request(http.MethodGet, "/users?search=e2e-buyer&status=active", "", http.StatusOK, &users)
	if users.Total != 1 || len(users.Items) != 1 || users.Items[0].ID != buyerID {
		t.Fatalf("users = %+v, want the active buyer", users)
	}
	request(http.MethodPatch, fmt.Sprintf("/users/%d/status", buyerID), `{"status":"banned"}`, http.StatusNoContent, nil)
	request(http.MethodGet, "/users?status=active", "", http.StatusOK, &users)
	if users.Total != 0 || users.Items == nil || len(users.Items) != 0 {
		t.Fatalf("users = %+v, want an empty active page", users)
	}

	var shops httpx.PageResponse[adminhttp.ShopResponse]
	request(http.MethodGet, "/shops?search=E2E+Shop&status=active", "", http.StatusOK, &shops)
	if shops.Total != 1 || len(shops.Items) != 1 || shops.Items[0].ProductCount != 1 || shops.Items[0].SKUCount != 1 {
		t.Fatalf("shops = %+v, want the merchant with one product and SKU", shops)
	}
	shopPath := fmt.Sprintf("/shops/%d", shops.Items[0].ID)
	request(http.MethodPatch, shopPath+"/status", `{"status":"banned"}`, http.StatusNoContent, nil)
	var shop adminhttp.ShopResponse
	request(http.MethodGet, shopPath, "", http.StatusOK, &shop)
	if shop.Status != "banned" || shop.OnShelfProductCount != 1 {
		t.Fatalf("shop = %+v, want the banned merchant and its aggregates", shop)
	}
	if _, err := testPool.Exec(ctx, `INSERT INTO product_categories (shop_id, name) VALUES ($1, 'Apparel')`, shop.ID); err != nil {
		t.Fatal(err)
	}
	var categories []adminhttp.CategoryResponse
	request(http.MethodGet, shopPath+"/categories", "", http.StatusOK, &categories)
	if len(categories) != 1 || categories[0].Name != "Apparel" {
		t.Fatalf("categories = %+v, want Apparel", categories)
	}
	var products httpx.PageResponse[adminhttp.AdminProductResponse]
	request(http.MethodGet, shopPath+"/products?status=on_shelf", "", http.StatusOK, &products)
	if len(products.Items) != 1 || products.Items[0].TotalStock != 10 || products.Items[0].CategoryName != nil {
		t.Fatalf("products = %+v, want the uncategorized product with stock", products)
	}
	var inventory httpx.PageResponse[adminhttp.AdminInventoryItemResponse]
	request(http.MethodGet, shopPath+"/inventory?search=Size", "", http.StatusOK, &inventory)
	if len(inventory.Items) != 1 || inventory.Items[0].SKUID != skuID || inventory.Items[0].PriceCents != price {
		t.Fatalf("inventory = %+v, want the matching SKU", inventory)
	}
}
