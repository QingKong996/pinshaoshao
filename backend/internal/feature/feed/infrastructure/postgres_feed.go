package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"pinshaoshao/internal/feature/feed/application"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const feedProductSelect = `SELECT p.id, p.shop_id, s.name, p.name, p.description, pc.name,
       MIN(ps.price_cents)::BIGINT, MAX(ps.price_cents)::BIGINT
FROM products p
JOIN shops s ON s.id = p.shop_id
JOIN product_skus ps ON ps.product_id = p.id AND ps.is_enabled
JOIN inventory_items ii ON ii.sku_id = ps.id
LEFT JOIN product_categories pc ON pc.id = p.category_id
WHERE p.status = 'on_shelf'
  AND s.status = 'active'
  AND ii.total_stock - ii.frozen_stock > 0`

const feedProductCount = `SELECT COUNT(*)::BIGINT
FROM products p
JOIN shops s ON s.id = p.shop_id
WHERE p.status = 'on_shelf'
  AND s.status = 'active'
  AND EXISTS (
      SELECT 1
      FROM product_skus ps
      JOIN inventory_items ii ON ii.sku_id = ps.id
      WHERE ps.product_id = p.id
        AND ps.is_enabled
        AND ii.total_stock - ii.frozen_stock > 0
  )`

type FeedRepository struct {
	pool *pgxpool.Pool
}

func NewFeedRepository(pool *pgxpool.Pool) *FeedRepository {
	return &FeedRepository{pool: pool}
}

func (r *FeedRepository) List(ctx context.Context, userID int, page int, pageSize int, afterProductID int) (*application.FeedResult, error) {
	const query = feedProductSelect + `
  AND ($4::BIGINT = 0 OR (hashtextextended(p.id::text, $1::BIGINT), p.id) >
     (hashtextextended($4::BIGINT::text, $1::BIGINT), $4::BIGINT))
GROUP BY p.id, s.name, pc.name
ORDER BY hashtextextended(p.id::text, $1::BIGINT), p.id
LIMIT $2 OFFSET $3`
	result := &application.FeedResult{Items: make([]application.FeedItem, 0), Page: page, PageSize: pageSize}
	offset := 0
	if afterProductID == 0 {
		offset = (page - 1) * pageSize
	}
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, feedProductCount).Scan(&result.Total); err != nil || result.Total == 0 {
			return err
		}
		rows, err := tx.Query(ctx, query, userID, pageSize+1, offset, afterProductID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			item, err := scanFeedItem(rows)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, *item)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("repository.ListFeed: %w", err)
	}
	if len(result.Items) > pageSize {
		nextID := result.Items[pageSize-1].ID
		result.NextProductID = &nextID
		result.Items = result.Items[:pageSize]
	}
	return result, nil
}

func scanFeedItem(row pgx.Row) (*application.FeedItem, error) {
	var item application.FeedItem

	err := row.Scan(
		&item.ID,
		&item.ShopID,
		&item.ShopName,
		&item.Name,
		&item.Description,
		&item.CategoryName,
		&item.MinPriceCents,
		&item.MaxPriceCents,
	)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *FeedRepository) Get(ctx context.Context, productID int) (*application.ProductDetail, error) {
	var result *application.ProductDetail

	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	}, func(tx pgx.Tx) error {
		detail, err := loadProductDetail(ctx, tx, productID)
		if err != nil {
			return err
		}

		skus, err := loadProductSKUs(ctx, tx, productID)
		if err != nil {
			return err
		}
		detail.SKUs = skus
		result = detail
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("repository.GetProductDetail: %w", err)
	}
	return result, nil
}

func loadProductDetail(ctx context.Context, db pgx.Tx, productID int) (*application.ProductDetail, error) {
	const query = `SELECT p.id, p.shop_id, s.name, p.name, p.description, pc.name
FROM products p
JOIN shops s ON s.id = p.shop_id
LEFT JOIN product_categories pc ON pc.id = p.category_id
WHERE p.id = $1 AND p.status = 'on_shelf' AND s.status = 'active'`

	var detail application.ProductDetail
	if err := db.QueryRow(ctx, query, productID).Scan(
		&detail.ID,
		&detail.ShopID,
		&detail.ShopName,
		&detail.Name,
		&detail.Description,
		&detail.CategoryName,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, application.ErrProductNotFound
		}
		return nil, err
	}
	return &detail, nil
}

func loadProductSKUs(ctx context.Context, db pgx.Tx, productID int) ([]application.ProductSKU, error) {
	const query = `SELECT ps.id, ps.specs, ps.price_cents, ps.is_enabled,
       COALESCE(ii.total_stock - ii.frozen_stock, 0)::BIGINT
FROM product_skus ps
LEFT JOIN inventory_items ii ON ii.sku_id = ps.id
WHERE ps.product_id = $1
ORDER BY ps.price_cents, ps.id`

	rows, err := db.Query(ctx, query, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	skus := make([]application.ProductSKU, 0)
	for rows.Next() {
		var sku application.ProductSKU
		if err := rows.Scan(
			&sku.ID,
			&sku.Specs,
			&sku.PriceCents,
			&sku.IsEnabled,
			&sku.AvailableStock,
		); err != nil {
			return nil, err
		}
		skus = append(skus, sku)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return skus, nil
}
