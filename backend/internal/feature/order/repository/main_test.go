//go:build integration

package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pinshaoshao/internal/database"
	inventoryrepository "pinshaoshao/internal/feature/inventory/repository"
	ordermodel "pinshaoshao/internal/feature/order/model"
	orderrepository "pinshaoshao/internal/feature/order/repository"
	"pinshaoshao/internal/feature/product/catalogport"
	productmodel "pinshaoshao/internal/feature/product/model"
	productrepository "pinshaoshao/internal/feature/product/repository"
	shopmodel "pinshaoshao/internal/feature/shop/model"
	shoprepository "pinshaoshao/internal/feature/shop/repository"
	usermodel "pinshaoshao/internal/feature/user/model"
	userrepository "pinshaoshao/internal/feature/user/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()

	container, err := postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("pinshaoshao_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Fatalf("start postgres container: %v", err)
	}

	dsn := container.MustConnectionString(ctx, "sslmode=disable")
	if err := migrate(ctx, dsn); err != nil {
		log.Fatalf("migrate test database: %v", err)
	}

	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("connect test database: %v", err)
	}

	code := m.Run()

	testPool.Close()
	if err := testcontainers.TerminateContainer(container); err != nil {
		log.Printf("terminate postgres container: %v", err)
	}
	os.Exit(code)
}

func migrate(ctx context.Context, dsn string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	goose.SetLogger(goose.NopLogger())
	return goose.UpContext(ctx, db, filepath.Join("..", "..", "..", "..", "migrations"))
}

func resetDatabase(t *testing.T) {
	t.Helper()

	const query = `TRUNCATE users, sessions, shops, shop_sessions, cart_items,
products, product_skus, inventory_items, orders, sub_orders, order_item_snapshots
RESTART IDENTITY CASCADE`
	if _, err := testPool.Exec(context.Background(), query); err != nil {
		t.Fatalf("reset database: %v", err)
	}
}

func requireErrorIs(t *testing.T, err, target error) {
	t.Helper()

	if !errors.Is(err, target) {
		t.Fatalf("error = %v, want %v", err, target)
	}
}

func insertBuyer(t *testing.T, username string) *usermodel.User {
	t.Helper()

	user := &usermodel.User{
		Username:     username,
		PasswordHash: "test-password-hash",
	}
	userRepo := userrepository.NewUserRepository(testPool)
	if err := userRepo.CreateUser(context.Background(), user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := userRepo.CreateSession(
		context.Background(),
		user,
		[]byte("test-session-"+username),
	); err != nil {
		t.Fatalf("create user session: %v", err)
	}
	return user
}

func insertCatalogSKU(
	t *testing.T,
	shopUsername string,
	shopName string,
	status productmodel.ProductStatus,
	enabled bool,
	priceCents int64,
	totalStock int,
) (*shopmodel.Shop, *productmodel.Product, *productmodel.ProductSKU) {
	t.Helper()
	ctx := context.Background()

	shop := &shopmodel.Shop{
		Username:     shopUsername,
		Name:         shopName,
		PasswordHash: "test-password-hash",
		Email:        shopUsername + "@example.com",
	}
	shopRepo := shoprepository.NewShopRepository(testPool)
	if err := shopRepo.CreateShop(ctx, shop); err != nil {
		t.Fatalf("create shop: %v", err)
	}
	if err := shopRepo.CreateSession(ctx, shop, []byte("test-shop-session-"+shopUsername)); err != nil {
		t.Fatalf("create shop session: %v", err)
	}

	productRepository := productrepository.NewProductRepository(testPool)
	product := &productmodel.Product{
		ShopID: shop.ID,
		Name:   "T-shirt",
		Status: status,
	}
	if err := productRepository.CreateProduct(ctx, product); err != nil {
		t.Fatalf("create product: %v", err)
	}

	sku := &productmodel.ProductSKU{
		ProductID:  product.ID,
		Specs:      map[string]string{"color": "black"},
		PriceCents: priceCents,
		IsEnabled:  enabled,
	}
	if err := database.NewTransactor(testPool).WithinTx(ctx, func(ctx context.Context) error {
		if err := productrepository.NewProductSKURepository(testPool).CreateProductSKU(ctx, sku); err != nil {
			return err
		}
		return inventoryrepository.NewInventoryRepository(testPool).CreateEmptyForSKU(ctx, sku.ID)
	}); err != nil {
		t.Fatalf("create sku: %v", err)
	}
	if _, err := testPool.Exec(ctx, `UPDATE inventory_items SET total_stock = $1 WHERE sku_id = $2`, totalStock, sku.ID); err != nil {
		t.Fatalf("set inventory: %v", err)
	}
	return shop, product, sku
}

type testOrderLine struct {
	SKUID    int
	Quantity int
}

func lockCatalogSKUs(t *testing.T, ctx context.Context, skuIDs []int64) map[int]catalogport.SKU {
	t.Helper()
	var catalog map[int]catalogport.SKU
	if err := database.NewTransactor(testPool).WithinTx(ctx, func(ctx context.Context) error {
		var err error
		catalog, err = productrepository.NewProductSKURepository(testPool).LockSKUs(ctx, skuIDs)
		return err
	}); err != nil {
		t.Fatalf("lock catalog SKUs: %v", err)
	}
	return catalog
}

func createTestOrder(
	t *testing.T,
	userID int,
	checkoutKey string,
	lines []testOrderLine,
) *ordermodel.Order {
	t.Helper()

	ctx := context.Background()
	repository := orderrepository.NewOrderRepository(testPool)
	skuIDs := make([]int64, 0, len(lines))
	for _, line := range lines {
		skuIDs = append(skuIDs, int64(line.SKUID))
	}
	catalog := lockCatalogSKUs(t, ctx, skuIDs)
	items := make([]ordermodel.CheckoutItem, 0, len(lines))
	for _, line := range lines {
		sku, ok := catalog[line.SKUID]
		if !ok {
			t.Fatalf("catalog SKU %d not found", line.SKUID)
		}
		items = append(items, ordermodel.CheckoutItem{
			ProductID:      sku.ProductID,
			SKUID:          sku.SKUID,
			ProductName:    sku.ProductName,
			Specs:          sku.Specs,
			UnitPriceCents: sku.PriceCents,
			Quantity:       line.Quantity,
			ShopID:         sku.ShopID,
			ShopName:       sku.ShopName,
		})
	}
	draft, err := ordermodel.NewCheckoutDraft(items, time.Now())
	if err != nil {
		t.Fatalf("build checkout draft: %v", err)
	}
	if checkoutKey == "" {
		checkoutKey = uuid.NewString()
	}
	claim, err := repository.ClaimCheckout(ctx, userID, ordermodel.CheckoutClaim{
		CheckoutKey:     checkoutKey,
		RequestHash:     testRequestHash("a"),
		ReceiverName:    "Alice",
		ReceiverPhone:   "13800138000",
		ShippingAddress: "Shanghai",
	})
	if err != nil {
		t.Fatalf("claim checkout: %v", err)
	}
	if !claim.Created {
		t.Fatalf("checkout claim = %+v, want a new order", claim)
	}
	if err := repository.SaveCheckout(ctx, claim.OrderID, draft); err != nil {
		t.Fatalf("save checkout: %v", err)
	}
	order, err := repository.Get(ctx, userID, claim.OrderID)
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	return order
}

func testRequestHash(suffix string) string {
	return strings.Repeat(suffix, 64)[:64]
}

func testCheckoutKeyFor(index int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", index)
}

func newTestOrderRepository() *orderrepository.OrderRepository {
	return orderrepository.NewOrderRepository(testPool)
}
