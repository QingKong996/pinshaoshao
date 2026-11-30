package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/inventory/apperr"
	"pinshaoshao/internal/feature/inventory/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const inventorySelect = `SELECT ps.id, ps.product_id, p.name, p.category_id, pc.name, ps.specs, ps.price_cents,
       ii.total_stock, ii.frozen_stock, ii.version, ps.is_enabled, ii.updated_at
FROM inventory_items ii
JOIN product_skus ps ON ps.id = ii.sku_id
JOIN products p ON p.id = ps.product_id
LEFT JOIN product_categories pc ON pc.id = p.category_id`

type InventoryRepository struct {
	pool *pgxpool.Pool
}

func NewInventoryRepository(pool *pgxpool.Pool) *InventoryRepository {
	return &InventoryRepository{pool: pool}
}

func (r *InventoryRepository) ListInventoryByShopID(
	ctx context.Context,
	shopID int,
) ([]model.InventoryItem, error) {
	query := inventorySelect +
		` WHERE p.shop_id = $1 ORDER BY (ii.total_stock - ii.frozen_stock) ASC, p.id, ps.id`

	items, err := queryInventory(ctx, database.Conn(ctx, r.pool), query, shopID)
	if err != nil {
		return nil, fmt.Errorf("repository.ListInventoryByShopID: %w", err)
	}
	return items, nil
}

func (r *InventoryRepository) LockInventoryItem(
	ctx context.Context,
	shopID int,
	skuID int,
) (*model.InventoryItem, error) {
	query := inventorySelect +
		` WHERE ii.sku_id = $1 AND p.shop_id = $2 FOR UPDATE OF ii`
	item, err := queryInventoryItem(ctx, database.Conn(ctx, r.pool), query, skuID, shopID)
	if err != nil {
		return nil, fmt.Errorf("repository.LockInventoryItem: %w", err)
	}
	return item, nil
}

func (r *InventoryRepository) UpdateInventoryTotalStock(
	ctx context.Context,
	skuID int,
	totalStock int,
) (int64, time.Time, error) {
	const query = `UPDATE inventory_items
SET total_stock = $1, version = version + 1, updated_at = now()
WHERE sku_id = $2
RETURNING version, updated_at`
	var version int64
	var updatedAt time.Time
	if err := database.Conn(ctx, r.pool).QueryRow(ctx, query, totalStock, skuID).Scan(&version, &updatedAt); err != nil {
		return 0, time.Time{}, fmt.Errorf("repository.UpdateInventoryTotalStock: %w", err)
	}
	return version, updatedAt, nil
}

func (r *InventoryRepository) CreateEmptyForSKU(ctx context.Context, skuID int) error {
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, `INSERT INTO inventory_items (sku_id) VALUES ($1)`, skuID); err != nil {
		return fmt.Errorf("repository.CreateEmptyForSKU: %w", err)
	}
	return nil
}

func (r *InventoryRepository) LockItemStock(
	ctx context.Context,
	productID int,
	skuID int,
) (*model.ReservationStock, error) {
	const query = `SELECT ii.sku_id, ii.total_stock, ii.frozen_stock
FROM inventory_items ii
JOIN product_skus ps ON ps.id = ii.sku_id
WHERE ps.product_id = $1 AND ii.sku_id = $2
FOR UPDATE OF ii`

	var stock model.ReservationStock
	if err := database.Conn(ctx, r.pool).QueryRow(ctx, query, productID, skuID).Scan(
		&stock.SKUID,
		&stock.TotalStock,
		&stock.FrozenStock,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("repository.LockItemStock: %w", apperr.ErrInventoryItemNotFound)
		}
		return nil, fmt.Errorf("repository.LockItemStock: %w", err)
	}
	return &stock, nil
}

func (r *InventoryRepository) ListItemStocksForProduct(
	ctx context.Context,
	productID int,
) ([]model.ReservationStock, error) {
	const query = `SELECT ii.sku_id, ii.total_stock, ii.frozen_stock
FROM inventory_items ii
JOIN product_skus ps ON ps.id = ii.sku_id
WHERE ps.product_id = $1
ORDER BY ii.sku_id
FOR UPDATE OF ii`

	rows, err := database.Conn(ctx, r.pool).Query(ctx, query, productID)
	if err != nil {
		return nil, fmt.Errorf("repository.ListItemStocksForProduct: %w", err)
	}
	defer rows.Close()

	stocks := make([]model.ReservationStock, 0)
	for rows.Next() {
		var stock model.ReservationStock
		if err := rows.Scan(
			&stock.SKUID,
			&stock.TotalStock,
			&stock.FrozenStock,
		); err != nil {
			return nil, fmt.Errorf("repository.ListItemStocksForProduct: %w", err)
		}
		stocks = append(stocks, stock)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repository.ListItemStocksForProduct: %w", err)
	}
	return stocks, nil
}

func (r *InventoryRepository) DeleteForSKU(ctx context.Context, skuID int) error {
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, `DELETE FROM inventory_items WHERE sku_id = $1`, skuID); err != nil {
		return fmt.Errorf("repository.DeleteForSKU: %w", err)
	}
	return nil
}

func (r *InventoryRepository) DeleteForProduct(ctx context.Context, productID int) error {
	const query = `DELETE FROM inventory_items
WHERE sku_id IN (SELECT id FROM product_skus WHERE product_id = $1)`
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, query, productID); err != nil {
		return fmt.Errorf("repository.DeleteForProduct: %w", err)
	}
	return nil
}

func (r *InventoryRepository) LockReservationStocks(
	ctx context.Context,
	skuIDs []int64,
) (map[int]model.ReservationStock, error) {
	const query = `SELECT sku_id, total_stock, frozen_stock
FROM inventory_items
WHERE sku_id = ANY($1::bigint[])
ORDER BY sku_id
FOR UPDATE`

	rows, err := database.Conn(ctx, r.pool).Query(ctx, query, skuIDs)
	if err != nil {
		return nil, fmt.Errorf("repository.LockReservationStocks: %w", err)
	}
	defer rows.Close()

	result := make(map[int]model.ReservationStock, len(skuIDs))
	for rows.Next() {
		var stock model.ReservationStock
		if err := rows.Scan(
			&stock.SKUID,
			&stock.TotalStock,
			&stock.FrozenStock,
		); err != nil {
			return nil, fmt.Errorf("repository.LockReservationStocks: %w", err)
		}
		result[stock.SKUID] = stock
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repository.LockReservationStocks: %w", err)
	}
	return result, nil
}

func (r *InventoryRepository) SetFrozenStocks(
	ctx context.Context,
	updates []model.ReservationStock,
) error {
	if len(updates) == 0 {
		return nil
	}
	skuIDs := make([]int64, len(updates))
	frozen := make([]int32, len(updates))
	for i, item := range updates {
		skuIDs[i] = int64(item.SKUID)
		frozen[i] = int32(item.FrozenStock)
	}
	const query = `UPDATE inventory_items AS ii
SET frozen_stock = u.frozen_stock, version = ii.version + 1, updated_at = now()
FROM unnest($1::bigint[], $2::integer[]) AS u(sku_id, frozen_stock)
WHERE ii.sku_id = u.sku_id`
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, query, skuIDs, frozen); err != nil {
		return fmt.Errorf("repository.SetFrozenStocks: %w", err)
	}
	return nil
}

func (r *InventoryRepository) SetCommittedStocks(
	ctx context.Context,
	updates []model.ReservationStock,
) error {
	if len(updates) == 0 {
		return nil
	}
	skuIDs := make([]int64, len(updates))
	totals := make([]int32, len(updates))
	frozen := make([]int32, len(updates))
	for i, item := range updates {
		skuIDs[i] = int64(item.SKUID)
		totals[i] = int32(item.TotalStock)
		frozen[i] = int32(item.FrozenStock)
	}
	const query = `UPDATE inventory_items AS ii
SET total_stock = u.total_stock,
    frozen_stock = u.frozen_stock,
    version = ii.version + 1,
    updated_at = now()
FROM unnest($1::bigint[], $2::integer[], $3::integer[]) AS u(sku_id, total_stock, frozen_stock)
WHERE ii.sku_id = u.sku_id`
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, query, skuIDs, totals, frozen); err != nil {
		return fmt.Errorf("repository.SetCommittedStocks: %w", err)
	}
	return nil
}

func queryInventory(
	ctx context.Context,
	db database.DBTX,
	query string,
	args ...any,
) ([]model.InventoryItem, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]model.InventoryItem, 0)
	for rows.Next() {
		item, err := scanInventoryItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func queryInventoryItem(
	ctx context.Context,
	db database.DBTX,
	query string,
	args ...any,
) (*model.InventoryItem, error) {
	row := db.QueryRow(ctx, query, args...)
	item, err := scanInventoryItem(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.ErrInventoryItemNotFound
		}
		return nil, err
	}
	return item, nil
}

func scanInventoryItem(row pgx.Row) (*model.InventoryItem, error) {
	var item model.InventoryItem

	err := row.Scan(
		&item.SKUID,
		&item.ProductID,
		&item.ProductName,
		&item.CategoryID,
		&item.CategoryName,
		&item.Specs,
		&item.PriceCents,
		&item.TotalStock,
		&item.FrozenStock,
		&item.Version,
		&item.IsEnabled,
		&item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &item, nil
}
