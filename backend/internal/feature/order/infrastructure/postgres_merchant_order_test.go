//go:build integration

package infrastructure_test

import (
	"context"
	"errors"
	"math"
	"pinshaoshao/internal/feature/order/application"
	"testing"

	"pinshaoshao/internal/feature/order/domain"

	productdomain "pinshaoshao/internal/feature/product/domain"
)

func TestOrderRepositoryListsLargeItemCounts(t *testing.T) {
	ctx := context.Background()
	resetDatabase(t)
	user := insertBuyer(t, "buyer01")
	shop, product, firstSKU := insertCatalogSKU(t, "shop01", "Shop", productdomain.ProductStatusOnShelf, true, 1, math.MaxInt32)
	const insertSKU = `WITH sku AS (
    INSERT INTO product_skus (product_id, specs, price_cents)
    VALUES ($1, '{"color": "white"}', 1) RETURNING id
)
INSERT INTO inventory_items (sku_id, total_stock)
SELECT id, 1 FROM sku RETURNING sku_id`
	var secondSKUID int
	if err := testPool.QueryRow(ctx, insertSKU, product.ID).Scan(&secondSKUID); err != nil {
		t.Fatalf("create second SKU: %v", err)
	}
	repository := newTestOrderRepository()
	order := createTestOrder(t, user.ID, "", []testOrderLine{
		{SKUID: firstSKU.ID, Quantity: math.MaxInt32},
		{SKUID: secondSKUID, Quantity: 1},
	})

	const wantItemCount int64 = math.MaxInt32 + 1
	buyer, err := repository.List(ctx, user.ID, application.OrderListFilter{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("list buyer orders: %v", err)
	}
	if len(buyer.Orders) != 1 || buyer.Orders[0].ItemCount != wantItemCount {
		t.Fatalf("buyer orders = %+v, want one order with %d items", buyer.Orders, wantItemCount)
	}
	merchant, err := repository.ListMerchant(ctx, shop.ID, application.MerchantOrderListFilter{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("list merchant orders: %v", err)
	}
	if len(merchant.Orders) != 1 || merchant.Orders[0].ItemCount != wantItemCount {
		t.Fatalf("merchant orders = %+v, want one order with %d items", merchant.Orders, wantItemCount)
	}
	detail, err := repository.GetMerchant(ctx, shop.ID, order.SubOrders[0].ID)
	if err != nil {
		t.Fatalf("get merchant order: %v", err)
	}
	if detail.ItemCount != wantItemCount {
		t.Fatalf("merchant item count = %d, want %d", detail.ItemCount, wantItemCount)
	}
}

func TestOrderRepositoryListMerchantFiltersByShopAndStatus(t *testing.T) {
	ctx := context.Background()
	resetDatabase(t)
	user := insertBuyer(t, "buyer01")
	firstShop, _, firstSKU := insertCatalogSKU(t, "shop01", "First shop", productdomain.ProductStatusOnShelf, true, 1999, 10)
	secondShop, _, secondSKU := insertCatalogSKU(t, "shop02", "Second shop", productdomain.ProductStatusOnShelf, true, 2999, 10)
	repository := newTestOrderRepository()

	first := createTestOrder(t, user.ID, testCheckoutKeyFor(1), []testOrderLine{
		{SKUID: firstSKU.ID, Quantity: 1},
	})
	second := createTestOrder(t, user.ID, testCheckoutKeyFor(2), []testOrderLine{
		{SKUID: firstSKU.ID, Quantity: 2},
	})
	other := createTestOrder(t, user.ID, testCheckoutKeyFor(3), []testOrderLine{
		{SKUID: secondSKU.ID, Quantity: 1},
	})

	firstSubOrderID := first.SubOrders[0].ID
	if _, err := testPool.Exec(ctx, `UPDATE sub_orders SET status = 'awaiting_shipment' WHERE id = $1`, firstSubOrderID); err != nil {
		t.Fatalf("mark sub-order awaiting shipment: %v", err)
	}
	if _, err := testPool.Exec(
		ctx,
		`UPDATE orders SET status = 'paid', paid_at = now() WHERE id = $1`,
		first.ID,
	); err != nil {
		t.Fatalf("mark order paid: %v", err)
	}

	awaiting, err := repository.ListMerchant(ctx, firstShop.ID, application.MerchantOrderListFilter{
		Status:   domain.SubOrderStatusAwaitingShipment,
		Page:     1,
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("list awaiting merchant orders: %v", err)
	}
	if awaiting.Total != 1 || len(awaiting.Orders) != 1 {
		t.Fatalf("awaiting orders = %+v, want one order", awaiting)
	}
	got := awaiting.Orders[0]
	if got.ID != firstSubOrderID || got.OrderID != first.ID || got.TotalAmountCents != 1999 || got.ItemCount != 1 {
		t.Fatalf("awaiting order = %+v", got)
	}
	if got.PaidAt == nil {
		t.Fatal("paid_at = nil, want a timestamp")
	}

	receiver, err := repository.GetMerchantReceiver(ctx, firstShop.ID, firstSubOrderID)
	if err != nil {
		t.Fatalf("get merchant receiver: %v", err)
	}
	if receiver.ReceiverName != "Alice" ||
		receiver.ReceiverPhone != "13800138000" ||
		receiver.ShippingAddress != "Shanghai" {
		t.Fatalf("receiver = %+v", receiver)
	}

	if _, err := repository.GetMerchantReceiver(
		ctx,
		secondShop.ID,
		firstSubOrderID,
	); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("other shop receiver error = %v, want %v", err, domain.ErrOrderNotFound)
	}
	pendingReceiver, err := repository.GetMerchantReceiver(
		ctx,
		firstShop.ID,
		second.SubOrders[0].ID,
	)
	if err != nil {
		t.Fatalf("get pending receiver: %v", err)
	}
	if pendingReceiver.Status != domain.SubOrderStatusPendingPayment {
		t.Fatalf("pending receiver = %+v, want pending status", pendingReceiver)
	}

	firstPage, err := repository.ListMerchant(ctx, firstShop.ID, application.MerchantOrderListFilter{Page: 1, PageSize: 1})
	if err != nil {
		t.Fatalf("list first merchant page: %v", err)
	}
	if firstPage.Total != 2 || len(firstPage.Orders) != 1 {
		t.Fatalf("first merchant page = %+v, want total 2 with 1 item", firstPage)
	}
	if firstPage.Orders[0].OrderID != second.ID {
		t.Fatalf("first merchant order = %d, want newest order %d", firstPage.Orders[0].OrderID, second.ID)
	}
	secondPage, err := repository.ListMerchant(ctx, firstShop.ID, application.MerchantOrderListFilter{Page: 2, PageSize: 1})
	if err != nil {
		t.Fatalf("list second merchant page: %v", err)
	}
	if secondPage.Total != 2 || len(secondPage.Orders) != 1 || secondPage.Orders[0].OrderID != first.ID {
		t.Fatalf("second merchant page = %+v, want order %d", secondPage, first.ID)
	}

	otherShopOrders, err := repository.ListMerchant(ctx, secondShop.ID, application.MerchantOrderListFilter{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("list other shop orders: %v", err)
	}
	if otherShopOrders.Total != 1 || len(otherShopOrders.Orders) != 1 || otherShopOrders.Orders[0].OrderID != other.ID {
		t.Fatalf("other shop orders = %+v, want order %d", otherShopOrders, other.ID)
	}
}

func TestOrderRepositoryGetMerchantIsScopedToShop(t *testing.T) {
	ctx := context.Background()
	resetDatabase(t)
	user := insertBuyer(t, "buyer01")
	firstShop, _, firstSKU := insertCatalogSKU(t, "shop01", "First shop", productdomain.ProductStatusOnShelf, true, 1999, 10)
	secondShop, _, _ := insertCatalogSKU(t, "shop02", "Second shop", productdomain.ProductStatusOnShelf, true, 2999, 10)
	repository := newTestOrderRepository()

	created := createTestOrder(t, user.ID, "", []testOrderLine{
		{SKUID: firstSKU.ID, Quantity: 2},
	})
	subOrderID := created.SubOrders[0].ID

	detail, err := repository.GetMerchant(ctx, firstShop.ID, subOrderID)
	if err != nil {
		t.Fatalf("get merchant order: %v", err)
	}
	if detail.ID != subOrderID ||
		detail.OrderID != created.ID ||
		detail.TotalAmountCents != 3998 ||
		detail.ItemCount != 2 {
		t.Fatalf("merchant order = %+v", detail)
	}
	if len(detail.Items) != 1 ||
		detail.Items[0].ProductID != firstSKU.ProductID ||
		detail.Items[0].SKUID != firstSKU.ID ||
		detail.Items[0].Quantity != 2 ||
		detail.Items[0].LineAmountCents != 3998 {
		t.Fatalf("merchant order items = %+v", detail.Items)
	}

	if _, err := repository.GetMerchant(ctx, secondShop.ID, subOrderID); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("error = %v, want %v", err, domain.ErrOrderNotFound)
	}
}
