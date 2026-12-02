package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/product/application"
	"pinshaoshao/internal/feature/product/domain"

	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const productColumns = `id, shop_id, name, description, status, category_id, created_at, updated_at`

const productSummarySelect = `SELECT p.id, p.shop_id, p.name, p.description, p.status, p.category_id,
       p.created_at, p.updated_at, pc.name,
       COUNT(ps.id)::BIGINT,
       MIN(ps.price_cents)::BIGINT,
       MAX(ps.price_cents)::BIGINT
FROM products p
LEFT JOIN product_categories pc ON pc.id = p.category_id
LEFT JOIN product_skus ps ON ps.product_id = p.id`

type ProductRepository struct {
	pool *pgxpool.Pool
}

func NewProductRepository(pool *pgxpool.Pool) *ProductRepository {
	return &ProductRepository{pool: pool}
}

func (r *ProductRepository) CreateProduct(ctx context.Context, product *domain.Product) error {
	const query = `INSERT INTO products (shop_id, name, description, status, category_id) VALUES ($1, $2, $3, $4, $5) RETURNING id`

	err := database.Conn(ctx, r.pool).QueryRow(ctx, query, product.ShopID, product.Name, product.Description, product.Status, product.CategoryID).Scan(&product.ID)
	if err != nil {
		return fmt.Errorf("repository.CreateProduct: %w", mapProductWriteError(err))
	}
	return nil
}

func (r *ProductRepository) GetProductByID(ctx context.Context, id int) (*domain.Product, error) {
	const query = `SELECT ` + productColumns + ` FROM products WHERE id = $1`

	product, err := scanProduct(r.pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("repository.GetProductByID: %w", domain.ErrProductNotFound)
		}
		return nil, fmt.Errorf("repository.GetProductByID: %w", err)
	}
	return product, nil
}

// GetProductSummaryByID returns a product of the shop with its category and SKU aggregates.
func (r *ProductRepository) GetProductSummaryByID(ctx context.Context, shopID int, productID int) (*application.ProductSummary, error) {
	query := productSummarySelect + ` WHERE p.shop_id = $1 AND p.id = $2 GROUP BY p.id, pc.name`

	summary, err := scanProductSummary(database.Conn(ctx, r.pool).QueryRow(ctx, query, shopID, productID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("repository.GetProductSummaryByID: %w", domain.ErrProductNotFound)
		}
		return nil, fmt.Errorf("repository.GetProductSummaryByID: %w", err)
	}
	return summary, nil
}

// ListProductSummaries returns a filtered and sorted page of products with their aggregates.
func (r *ProductRepository) ListProductSummaries(ctx context.Context, shopID int, filter application.ProductListFilter) (*application.ProductListResult, error) {
	where, args := productSummaryFilter(shopID, filter)

	countQuery := `SELECT COUNT(*)::BIGINT FROM products p ` + where

	orderBy, err := productSummaryOrderBy(filter.Sort, filter.Order)
	if err != nil {
		return nil, fmt.Errorf("repository.ListProductSummaries: %w", err)
	}

	limitIndex := len(args) + 1
	offsetIndex := len(args) + 2
	query := fmt.Sprintf(
		"%s %s GROUP BY p.id, pc.name ORDER BY %s LIMIT $%d OFFSET $%d",
		productSummarySelect,
		where,
		orderBy,
		limitIndex,
		offsetIndex,
	)
	listArgs := append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)

	var total int64
	var summaries []application.ProductSummary
	err = pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, query, listArgs...)
		if err != nil {
			return err
		}
		summaries, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (application.ProductSummary, error) {
			summary, err := scanProductSummary(row)
			if err != nil {
				return application.ProductSummary{}, err
			}
			return *summary, nil
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("repository.ListProductSummaries: %w", err)
	}
	return &application.ProductListResult{Products: summaries, Total: total}, nil
}

func productSummaryFilter(shopID int, filter application.ProductListFilter) (string, []any) {
	conditions := []string{"p.shop_id = $1"}
	args := []any{shopID}

	if filter.Search != "" {
		args = append(args, "%"+filter.Search+"%")
		conditions = append(conditions, fmt.Sprintf(
			"(p.name ILIKE $%d OR p.description ILIKE $%d)",
			len(args),
			len(args),
		))
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		conditions = append(conditions, fmt.Sprintf("p.status = $%d", len(args)))
	}
	if filter.CategoryID != nil {
		args = append(args, *filter.CategoryID)
		conditions = append(conditions, fmt.Sprintf("p.category_id = $%d", len(args)))
	}
	if filter.Uncategorized {
		conditions = append(conditions, "p.category_id IS NULL")
	}

	return "WHERE " + strings.Join(conditions, " AND "), args
}

func productSummaryOrderBy(sort application.ProductSort, order application.ProductSortOrder) (string, error) {
	var expression string
	switch sort {
	case application.ProductSortCreatedAt:
		expression = "p.created_at"
	case application.ProductSortUpdatedAt:
		expression = "p.updated_at"
	case application.ProductSortName:
		expression = "LOWER(p.name)"
	case application.ProductSortCategory:
		expression = "LOWER(pc.name)"
	case application.ProductSortStatus:
		expression = "p.status"
	case application.ProductSortSKUCount:
		expression = "COUNT(ps.id)"
	case application.ProductSortMinPrice:
		expression = "MIN(ps.price_cents)"
	default:
		return "", domain.ErrInvalidProductListQuery
	}

	var direction string
	switch order {
	case application.ProductSortOrderAsc:
		direction = "ASC"
	case application.ProductSortOrderDesc:
		direction = "DESC"
	default:
		return "", domain.ErrInvalidProductListQuery
	}

	return fmt.Sprintf("%s %s NULLS LAST, p.id %s", expression, direction, direction), nil
}

func (r *ProductRepository) UpdateProduct(ctx context.Context, product *domain.Product) error {
	const query = `UPDATE products SET name = $1, description = $2, status = $3, category_id = $4, updated_at = now() WHERE id = $5 AND shop_id = $6`

	tag, err := database.Conn(ctx, r.pool).Exec(ctx, query, product.Name, product.Description, product.Status, product.CategoryID, product.ID, product.ShopID)
	if err != nil {
		return fmt.Errorf("repository.UpdateProduct: %w", mapProductWriteError(err))
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("repository.UpdateProduct: %w", domain.ErrProductNotFound)
	}
	return nil
}

func (repository *ProductRepository) UpdateProductStatus(ctx context.Context, product *domain.Product) error {
	const query = `UPDATE products SET status = $1, updated_at = now() WHERE id = $2 AND shop_id = $3`
	tag, err := database.Conn(ctx, repository.pool).Exec(ctx, query, product.Status, product.ID, product.ShopID)
	if err != nil {
		return fmt.Errorf("repository.UpdateProductStatus: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrProductNotFound
	}
	return nil
}

func mapProductWriteError(err error) error {
	var postgresErr *pgconn.PgError
	if errors.As(err, &postgresErr) && postgresErr.Code == "23503" && postgresErr.ConstraintName == "products_category_id_fkey" {
		return domain.ErrInvalidCategoryID
	}
	return err
}

// LockProduct locks a product owned by the shop for a later delete.
func (r *ProductRepository) LockProduct(ctx context.Context, shopID int, productID int) error {
	const query = `SELECT id FROM products WHERE id = $1 AND shop_id = $2 FOR UPDATE`

	var id int
	if err := database.Conn(ctx, r.pool).QueryRow(ctx, query, productID, shopID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("repository.LockProduct: %w", domain.ErrProductNotFound)
		}
		return fmt.Errorf("repository.LockProduct: %w", err)
	}
	return nil
}

// DeleteProduct removes a product already locked by LockProduct.
func (r *ProductRepository) DeleteProduct(ctx context.Context, shopID int, productID int) error {
	tag, err := database.Conn(ctx, r.pool).Exec(ctx, `DELETE FROM products WHERE id = $1 AND shop_id = $2`, productID, shopID)
	if err != nil {
		return fmt.Errorf("repository.DeleteProduct: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("repository.DeleteProduct: %w", domain.ErrProductNotFound)
	}
	return nil
}

func scanProduct(row pgx.Row) (*domain.Product, error) {
	var product domain.Product

	err := row.Scan(
		&product.ID,
		&product.ShopID,
		&product.Name,
		&product.Description,
		&product.Status,
		&product.CategoryID,
		&product.CreatedAt,
		&product.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &product, nil
}

func scanProductSummary(row pgx.Row) (*application.ProductSummary, error) {
	var summary application.ProductSummary

	err := row.Scan(
		&summary.ID,
		&summary.ShopID,
		&summary.Name,
		&summary.Description,
		&summary.Status,
		&summary.CategoryID,
		&summary.CreatedAt,
		&summary.UpdatedAt,
		&summary.CategoryName,
		&summary.SKUCount,
		&summary.MinPriceCents,
		&summary.MaxPriceCents,
	)
	if err != nil {
		return nil, err
	}
	return &summary, nil
}
