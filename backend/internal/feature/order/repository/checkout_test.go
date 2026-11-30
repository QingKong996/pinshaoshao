//go:build integration

package repository_test

import (
	"context"
	"testing"

	ordermodel "pinshaoshao/internal/feature/order/model"
	orderrepository "pinshaoshao/internal/feature/order/repository"
	productmodel "pinshaoshao/internal/feature/product/model"
	productrepository "pinshaoshao/internal/feature/product/repository"

	"github.com/google/uuid"
)

func TestOrderRepositoryClaimsCheckoutIdempotently(t *testing.T) {
	ctx := context.Background()
	resetDatabase(t)
	user := insertBuyer(t, "buyer01")
	repository := orderrepository.NewOrderRepository(testPool)
	checkoutKey := uuid.NewString()
	claim := ordermodel.CheckoutClaim{
		CheckoutKey:     checkoutKey,
		RequestHash:     testRequestHash("a"),
		ReceiverName:    "Alice",
		ReceiverPhone:   "13800138000",
		ShippingAddress: "Shanghai",
	}

	first, err := repository.ClaimCheckout(ctx, testPool, user.ID, claim)
	if err != nil {
		t.Fatalf("claim checkout: %v", err)
	}
	if !first.Created || first.OrderID == 0 {
		t.Fatalf("first claim = %+v", first)
	}

	replayed, err := repository.ClaimCheckout(ctx, testPool, user.ID, claim)
	if err != nil {
		t.Fatalf("replay checkout: %v", err)
	}
	if replayed.Created || replayed.OrderID != first.OrderID ||
		replayed.RequestHash != claim.RequestHash {
		t.Fatalf("replayed claim = %+v", replayed)
	}

	claim.RequestHash = testRequestHash("b")
	conflicting, err := repository.ClaimCheckout(ctx, testPool, user.ID, claim)
	if err != nil {
		t.Fatalf("claim conflicting checkout: %v", err)
	}
	if conflicting.Created ||
		conflicting.OrderID != first.OrderID ||
		conflicting.RequestHash != testRequestHash("a") {
		t.Fatalf("conflicting claim = %+v", conflicting)
	}

	order, err := repository.Get(ctx, user.ID, first.OrderID)
	if err != nil {
		t.Fatalf("get claimed order: %v", err)
	}
	if order.Status != ordermodel.OrderStatusPendingPayment {
		t.Fatalf("order status = %q, want pending_payment", order.Status)
	}
}

func TestOrderRepositorySavesCheckoutDraft(t *testing.T) {
	resetDatabase(t)
	user := insertBuyer(t, "buyer01")
	firstShop, _, firstSKU := insertCatalogSKU(
		t,
		"shop01",
		"First shop",
		productmodel.ProductStatusOnShelf,
		true,
		1999,
		10,
	)
	secondShop, _, secondSKU := insertCatalogSKU(
		t,
		"shop02",
		"Second shop",
		productmodel.ProductStatusOnShelf,
		true,
		2999,
		10,
	)

	order := createTestOrder(t, user.ID, uuid.NewString(), []testOrderLine{
		{SKUID: firstSKU.ID, Quantity: 2},
		{SKUID: secondSKU.ID, Quantity: 1},
	})
	if order.Status != ordermodel.OrderStatusPendingPayment || order.TotalAmountCents != 6997 {
		t.Fatalf("order = %+v, want pending payment total 6997", order)
	}
	if len(order.SubOrders) != 2 {
		t.Fatalf("sub-order count = %d, want 2", len(order.SubOrders))
	}
	if order.SubOrders[0].ShopID != firstShop.ID || len(order.SubOrders[0].Items) != 1 {
		t.Fatalf("first sub-order = %+v", order.SubOrders[0])
	}
	firstItem := order.SubOrders[0].Items[0]
	if firstItem.SKUID != firstSKU.ID ||
		firstItem.ProductName != "T-shirt" ||
		firstItem.Specs["color"] != "black" ||
		firstItem.UnitPriceCents != 1999 ||
		firstItem.Quantity != 2 ||
		firstItem.LineAmountCents != 3998 {
		t.Fatalf("first item = %+v", firstItem)
	}
	if order.SubOrders[1].ShopID != secondShop.ID || len(order.SubOrders[1].Items) != 1 {
		t.Fatalf("second sub-order = %+v", order.SubOrders[1])
	}
}

func TestProductRepositoryLocksCatalogSKUs(t *testing.T) {
	ctx := context.Background()
	resetDatabase(t)
	shop, product, available := insertCatalogSKU(
		t,
		"shop01",
		"Shop",
		productmodel.ProductStatusOnShelf,
		true,
		1999,
		10,
	)
	_, _, unavailable := insertCatalogSKU(
		t,
		"shop02",
		"Shop 2",
		productmodel.ProductStatusOffShelf,
		false,
		2999,
		10,
	)

	catalog, err := productrepository.NewProductSKURepository(testPool).LockSKUs(
		ctx,
		testPool,
		[]int64{int64(available.ID), int64(unavailable.ID), 999999},
	)
	if err != nil {
		t.Fatalf("lock catalog SKUs: %v", err)
	}
	if len(catalog) != 2 {
		t.Fatalf("catalog size = %d, want 2", len(catalog))
	}
	sku := catalog[available.ID]
	if sku.ProductID != product.ID ||
		sku.ShopID != shop.ID ||
		sku.ShopName != "Shop" ||
		!sku.Available() {
		t.Fatalf("available SKU = %+v", sku)
	}
	if catalog[unavailable.ID].Available() {
		t.Fatalf("unavailable SKU = %+v, want unavailable", catalog[unavailable.ID])
	}
}
