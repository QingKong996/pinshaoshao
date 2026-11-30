package repository

import (
	"context"
	"errors"
	"fmt"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/product/apperr"
	"pinshaoshao/internal/feature/product/catalogport"
	"pinshaoshao/internal/feature/product/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const foreignKeyViolationCode = "23503"

const productSKUColumns = `id, product_id, specs, price_cents, is_enabled, created_at, updated_at`

type ProductSKURepository struct {
	pool *pgxpool.Pool
}

func NewProductSKURepository(pool *pgxpool.Pool) *ProductSKURepository {
	return &ProductSKURepository{pool: pool}
}

func (r *ProductSKURepository) CreateProductSKU(ctx context.Context, db database.DBTX, sku *model.ProductSKU) error {
	if err := insertProductSKU(ctx, db, sku); err != nil {
		return fmt.Errorf("repository.CreateProductSKU: %w", err)
	}
	return nil
}

func (r *ProductSKURepository) UpdateProductSKU(
	ctx context.Context,
	db database.DBTX,
	productID int,
	skuID int,
	update *model.ProductSKUUpdate,
) (*model.ProductSKU, error) {
	sku, err := updateProductSKU(ctx, db, productID, skuID, update)
	if err != nil {
		return nil, fmt.Errorf("repository.UpdateProductSKU: %w", err)
	}
	return sku, nil
}

// DeleteProductSKU deletes a SKU already locked through LockProduct.
func (r *ProductSKURepository) DeleteProductSKU(ctx context.Context, db database.DBTX, productID int, skuID int) error {
	tag, err := db.Exec(ctx, `DELETE FROM product_skus WHERE product_id = $1 AND id = $2`, productID, skuID)
	if err != nil {
		return fmt.Errorf("repository.DeleteProductSKU: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("repository.DeleteProductSKU: %w", apperr.ErrProductSKUNotFound)
	}
	return nil
}

// LockProduct locks a product before its SKUs or inventory rows are changed.
func (r *ProductSKURepository) LockProduct(ctx context.Context, db database.DBTX, productID int) error {
	if err := lockProduct(ctx, db, productID); err != nil {
		return fmt.Errorf("repository.LockProduct: %w", err)
	}
	return nil
}

func lockProduct(ctx context.Context, db database.DBTX, productID int) error {
	const query = `SELECT id FROM products WHERE id = $1 FOR UPDATE`

	var id int
	if err := db.QueryRow(ctx, query, productID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ErrProductNotFound
		}
		return fmt.Errorf("lock product: %w", err)
	}
	return nil
}

func (r *ProductSKURepository) ListProductSKUsByProductID(ctx context.Context, productID int) ([]model.ProductSKU, error) {
	skus, err := listProductSKUs(ctx, r.pool, productID)
	if err != nil {
		return nil, fmt.Errorf("repository.ListProductSKUsByProductID: %w", err)
	}
	return skus, nil
}

func (r *ProductSKURepository) ListProductSKUs(
	ctx context.Context,
	db database.DBTX,
	productID int,
) ([]model.ProductSKU, error) {
	skus, err := listProductSKUs(ctx, db, productID)
	if err != nil {
		return nil, fmt.Errorf("repository.ListProductSKUs: %w", err)
	}
	return skus, nil
}

func (r *ProductSKURepository) LockSKUs(
	ctx context.Context,
	db database.DBTX,
	skuIDs []int64,
) (map[int]catalogport.SKU, error) {
	const query = `SELECT ps.id, p.id, p.name, ps.specs, ps.price_cents,
       p.shop_id, s.name, s.status::text, p.status::text, ps.is_enabled
FROM product_skus ps
JOIN products p ON p.id = ps.product_id
JOIN shops s ON s.id = p.shop_id
WHERE ps.id = ANY($1::bigint[])
ORDER BY p.id, ps.id
FOR SHARE OF p, ps, s`

	rows, err := db.Query(ctx, query, skuIDs)
	if err != nil {
		return nil, fmt.Errorf("repository.LockSKUs: %w", err)
	}
	defer rows.Close()

	result := make(map[int]catalogport.SKU, len(skuIDs))
	for rows.Next() {
		var sku catalogport.SKU
		if err := rows.Scan(
			&sku.SKUID,
			&sku.ProductID,
			&sku.ProductName,
			&sku.Specs,
			&sku.PriceCents,
			&sku.ShopID,
			&sku.ShopName,
			&sku.ShopStatus,
			&sku.Status,
			&sku.Enabled,
		); err != nil {
			return nil, fmt.Errorf("repository.LockSKUs: %w", err)
		}
		result[sku.SKUID] = sku
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repository.LockSKUs: %w", err)
	}
	return result, nil
}

func listProductSKUs(ctx context.Context, db database.DBTX, productID int) ([]model.ProductSKU, error) {
	const query = `SELECT ` + productSKUColumns + ` FROM product_skus WHERE product_id = $1 ORDER BY id`

	rows, err := db.Query(ctx, query, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	skus := make([]model.ProductSKU, 0)
	for rows.Next() {
		sku, err := scanProductSKU(rows)
		if err != nil {
			return nil, err
		}
		skus = append(skus, *sku)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return skus, nil
}

func insertProductSKU(ctx context.Context, db database.DBTX, sku *model.ProductSKU) error {
	const query = `INSERT INTO product_skus (product_id, specs, price_cents, is_enabled) VALUES ($1, $2, $3, $4) RETURNING id, created_at, updated_at`

	err := db.QueryRow(ctx, query, sku.ProductID, sku.Specs, sku.PriceCents, sku.IsEnabled).Scan(
		&sku.ID,
		&sku.CreatedAt,
		&sku.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch {
			case pgErr.Code == database.UniqueViolationCode && pgErr.ConstraintName == "product_skus_product_id_specs_key":
				return apperr.ErrProductSKUAlreadyExists
			case pgErr.Code == foreignKeyViolationCode:
				return apperr.ErrProductNotFound
			}
		}
		return err
	}
	return nil
}

func updateProductSKU(ctx context.Context, db database.DBTX, productID int, skuID int, update *model.ProductSKUUpdate) (*model.ProductSKU, error) {
	const query = `UPDATE product_skus SET
    specs = COALESCE($1::jsonb, specs),
    price_cents = COALESCE($2, price_cents),
    is_enabled = COALESCE($3, is_enabled),
    updated_at = now()
WHERE id = $4 AND product_id = $5
RETURNING ` + productSKUColumns

	var specs any
	if update.Specs != nil {
		specs = update.Specs
	}

	sku, err := scanProductSKU(db.QueryRow(ctx, query, specs, update.PriceCents, update.IsEnabled, skuID, productID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.ErrProductSKUNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == database.UniqueViolationCode && pgErr.ConstraintName == "product_skus_product_id_specs_key" {
			return nil, apperr.ErrProductSKUAlreadyExists
		}
		return nil, err
	}
	return sku, nil
}

func scanProductSKU(row pgx.Row) (*model.ProductSKU, error) {
	var sku model.ProductSKU

	err := row.Scan(
		&sku.ID,
		&sku.ProductID,
		&sku.Specs,
		&sku.PriceCents,
		&sku.IsEnabled,
		&sku.CreatedAt,
		&sku.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &sku, nil
}
