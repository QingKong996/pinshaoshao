package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/admin/application"
	"pinshaoshao/internal/feature/admin/domain"

	"github.com/jackc/pgx/v5"
)

const adminShopSelect = `SELECT sh.id, sh.username, sh.name, sh.description, COALESCE(sh.email, '') AS email, sh.status,
       COUNT(DISTINCT p.id)::BIGINT AS product_count,
       COUNT(DISTINCT p.id) FILTER (WHERE p.status = 'on_shelf')::BIGINT AS on_shelf_product_count,
       COUNT(DISTINCT ps.id)::BIGINT AS sku_count,
       sh.created_at, sh.updated_at
FROM shops sh
LEFT JOIN products p ON p.shop_id = sh.id
LEFT JOIN product_skus ps ON ps.product_id = p.id`

func (r *AdminRepository) ListUsers(
	ctx context.Context,
	filter application.ListFilter,
) ([]application.User, int64, error) {
	where, args := adminAccountFilter(filter,
		`(u.username ILIKE $%[1]d OR COALESCE(u.email, '') ILIKE $%[1]d)`, `u.status::text`)

	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*)::BIGINT FROM users u `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("repository.ListUsers: count: %w", err)
	}

	query := fmt.Sprintf(`SELECT u.id, u.username, COALESCE(u.email, '') AS email, u.status, u.created_at, u.updated_at
FROM users u %s
ORDER BY u.created_at DESC, u.id DESC
LIMIT $%d OFFSET $%d`, where, len(args)+1, len(args)+2)
	users, err := database.QueryStructs[application.User](ctx, r.pool, query, append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)...)
	if err != nil {
		return nil, 0, fmt.Errorf("repository.ListUsers: %w", err)
	}
	return users, total, nil
}

func (r *AdminRepository) ListShops(
	ctx context.Context,
	filter application.ListFilter,
) ([]application.Shop, int64, error) {
	where, args := adminAccountFilter(filter,
		`(sh.username ILIKE $%[1]d OR sh.name ILIKE $%[1]d OR COALESCE(sh.email, '') ILIKE $%[1]d)`, `sh.status::text`)

	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*)::BIGINT FROM shops sh `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("repository.ListShops: count: %w", err)
	}

	query := fmt.Sprintf(`%s %s
GROUP BY sh.id
ORDER BY sh.created_at DESC, sh.id DESC
LIMIT $%d OFFSET $%d`, adminShopSelect, where, len(args)+1, len(args)+2)
	shops, err := database.QueryStructs[application.Shop](ctx, r.pool, query, append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)...)
	if err != nil {
		return nil, 0, fmt.Errorf("repository.ListShops: %w", err)
	}
	return shops, total, nil
}

func (r *AdminRepository) GetShop(ctx context.Context, shopID int) (*application.Shop, error) {
	query := adminShopSelect + ` WHERE sh.id = $1 GROUP BY sh.id`
	shop, err := database.QueryStruct[application.Shop](ctx, r.pool, query, shopID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("repository.GetShop: %w", domain.ErrShopNotFound)
		}
		return nil, fmt.Errorf("repository.GetShop: %w", err)
	}
	return shop, nil
}

func (r *AdminRepository) ListShopCategories(
	ctx context.Context,
	shopID int,
) ([]application.Category, error) {
	const query = `SELECT pc.id, pc.name, COUNT(p.id)::BIGINT AS product_count, pc.created_at, pc.updated_at
FROM product_categories pc
LEFT JOIN products p ON p.category_id = pc.id
WHERE pc.shop_id = $1
GROUP BY pc.id
ORDER BY LOWER(pc.name), pc.id`

	categories, err := database.QueryStructs[application.Category](ctx, r.pool, query, shopID)
	if err != nil {
		return nil, fmt.Errorf("repository.ListShopCategories: %w", err)
	}
	return categories, nil
}

func (r *AdminRepository) ListShopProducts(
	ctx context.Context,
	shopID int,
	filter application.ProductFilter,
) ([]application.Product, int64, error) {
	where, args := adminProductFilter(shopID, filter)

	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*)::BIGINT FROM products p `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("repository.ListShopProducts: count: %w", err)
	}

	query := fmt.Sprintf(`SELECT p.id, p.name, p.description, p.status, p.category_id, pc.name AS category_name,
       COUNT(ps.id)::BIGINT AS sku_count,
       MIN(ps.price_cents)::BIGINT AS min_price_cents,
       MAX(ps.price_cents)::BIGINT AS max_price_cents,
       COALESCE(SUM(ii.total_stock), 0)::BIGINT AS total_stock,
       COALESCE(SUM(ii.total_stock - ii.frozen_stock), 0)::BIGINT AS available_stock,
       p.created_at, p.updated_at
FROM products p
LEFT JOIN product_categories pc ON pc.id = p.category_id
LEFT JOIN product_skus ps ON ps.product_id = p.id
LEFT JOIN inventory_items ii ON ii.sku_id = ps.id
%s
GROUP BY p.id, pc.name
ORDER BY p.created_at DESC, p.id DESC
LIMIT $%d OFFSET $%d`, where, len(args)+1, len(args)+2)
	products, err := database.QueryStructs[application.Product](ctx, r.pool, query, append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)...)
	if err != nil {
		return nil, 0, fmt.Errorf("repository.ListShopProducts: %w", err)
	}
	return products, total, nil
}

func (r *AdminRepository) ListShopInventory(
	ctx context.Context,
	shopID int,
	filter application.InventoryFilter,
) ([]application.InventoryItem, int64, error) {
	where, args := adminInventoryFilter(shopID, filter)

	var total int64
	countQuery := `SELECT COUNT(*)::BIGINT
FROM inventory_items ii
JOIN product_skus ps ON ps.id = ii.sku_id
JOIN products p ON p.id = ps.product_id ` + where
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("repository.ListShopInventory: count: %w", err)
	}

	query := fmt.Sprintf(`SELECT ps.id AS sku_id, p.id AS product_id, p.name AS product_name,
       p.status AS product_status, p.category_id, pc.name AS category_name,
       ps.specs, ps.price_cents, ii.total_stock, ii.frozen_stock,
       ii.total_stock - ii.frozen_stock AS available_stock, ps.is_enabled, ii.updated_at
FROM inventory_items ii
JOIN product_skus ps ON ps.id = ii.sku_id
JOIN products p ON p.id = ps.product_id
LEFT JOIN product_categories pc ON pc.id = p.category_id
%s
ORDER BY (ii.total_stock - ii.frozen_stock) ASC, p.id, ps.id
LIMIT $%d OFFSET $%d`, where, len(args)+1, len(args)+2)
	items, err := database.QueryStructs[application.InventoryItem](ctx, r.pool, query, append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)...)
	if err != nil {
		return nil, 0, fmt.Errorf("repository.ListShopInventory: %w", err)
	}
	return items, total, nil
}

func adminAccountFilter(filter application.ListFilter, searchClause, statusColumn string) (string, []any) {
	conditions := []string{"TRUE"}
	args := make([]any, 0, 2)

	if filter.Search != "" {
		args = append(args, "%"+filter.Search+"%")
		conditions = append(conditions, fmt.Sprintf(searchClause, len(args)))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		conditions = append(conditions, fmt.Sprintf(`%s = $%d`, statusColumn, len(args)))
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}

func adminProductFilter(shopID int, filter application.ProductFilter) (string, []any) {
	conditions := []string{"p.shop_id = $1"}
	args := []any{shopID}

	if filter.Search != "" {
		args = append(args, "%"+filter.Search+"%")
		conditions = append(conditions, fmt.Sprintf(
			`(p.name ILIKE $%[1]d OR p.description ILIKE $%[1]d)`,
			len(args),
		))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		conditions = append(conditions, fmt.Sprintf(`p.status::text = $%d`, len(args)))
	}
	if filter.CategoryID != nil {
		args = append(args, *filter.CategoryID)
		conditions = append(conditions, fmt.Sprintf(`p.category_id = $%d`, len(args)))
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}

func adminInventoryFilter(shopID int, filter application.InventoryFilter) (string, []any) {
	conditions := []string{"p.shop_id = $1"}
	args := []any{shopID}

	if filter.Search != "" {
		args = append(args, "%"+filter.Search+"%")
		conditions = append(conditions, fmt.Sprintf(
			`(p.name ILIKE $%[1]d OR ps.specs::text ILIKE $%[1]d)`,
			len(args),
		))
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}
