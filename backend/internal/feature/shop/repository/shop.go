package repository

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/shop/apperr"
	"pinshaoshao/internal/feature/shop/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const shopColumns = `id, username, name, description, password_hash, email, status, created_at, updated_at`

const aliasedShopColumns = `sh.id, sh.username, sh.name, sh.description, sh.password_hash, sh.email, sh.status, sh.created_at, sh.updated_at`

type ShopRepository struct {
	pool *pgxpool.Pool
}

func NewShopRepository(pool *pgxpool.Pool) *ShopRepository {
	return &ShopRepository{pool: pool}
}

func (r *ShopRepository) GetShopByUsername(ctx context.Context, username string) (*model.Shop, error) {
	const query = `SELECT ` + shopColumns + ` FROM shops WHERE username = $1`

	shop, err := scanShop(r.pool.QueryRow(ctx, query, username))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf(`repository.GetShopByUsername: %w`, apperr.ErrShopNotFound)
		}
		return nil, fmt.Errorf("repository.GetShopByUsername: %w", err)
	}
	return shop, nil
}

// GetShopByID returns the shop with the given ID.
func (r *ShopRepository) GetShopByID(ctx context.Context, id int) (*model.Shop, error) {
	const query = `SELECT ` + shopColumns + ` FROM shops WHERE id = $1`

	shop, err := scanShop(r.pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf(`repository.GetShopByID: %w`, apperr.ErrShopNotFound)
		}
		return nil, fmt.Errorf("repository.GetShopByID: %w", err)
	}
	return shop, nil
}

// GetShopBySessionTokenHash returns the owner of a non-expired shop session.
func (r *ShopRepository) GetShopBySessionTokenHash(ctx context.Context, tokenHash []byte) (*model.Shop, error) {
	const query = `SELECT ` + aliasedShopColumns + `
FROM shops sh
JOIN shop_sessions ss ON ss.shop_id = sh.id
WHERE ss.token_hash = $1 AND ss.expires_at > now()`

	shop, err := scanShop(r.pool.QueryRow(ctx, query, hex.EncodeToString(tokenHash)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("repository.GetShopBySessionTokenHash: %w", apperr.ErrInvalidShopSession)
		}
		return nil, fmt.Errorf("repository.GetShopBySessionTokenHash: %w", err)
	}
	return shop, nil
}

// UpdateShopProfile updates the editable profile fields and returns the stored shop.
func (r *ShopRepository) UpdateShopProfile(ctx context.Context, shop *model.Shop) (*model.Shop, error) {
	const query = `UPDATE shops SET name = $1, description = $2, updated_at = now() WHERE id = $3 RETURNING ` + shopColumns

	updated, err := scanShop(r.pool.QueryRow(ctx, query, shop.Name, shop.Description, shop.ID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("repository.UpdateShopProfile: %w", apperr.ErrShopNotFound)
		}
		return nil, fmt.Errorf("repository.UpdateShopProfile: %w", err)
	}
	return updated, nil
}

func (r *ShopRepository) CreateShop(
	ctx context.Context,
	shop *model.Shop,
) error {
	const query = `INSERT INTO shops (username, name, password_hash, email) VALUES ($1, $2, $3, $4) RETURNING id`

	err := database.Conn(ctx, r.pool).QueryRow(ctx, query, shop.Username, shop.Name, shop.PasswordHash, shop.Email).Scan(&shop.ID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == database.UniqueViolationCode {
			switch pgErr.ConstraintName {
			case "shops_username_key":
				return apperr.ErrShopUsernameTaken
			case "shops_email_key":
				return apperr.ErrShopEmailTaken
			}
		}
		return fmt.Errorf("repository.CreateShop: %w", err)
	}
	return nil
}

func (r *ShopRepository) CreateSession(
	ctx context.Context,
	shop *model.Shop,
	tokenHash []byte,
) error {
	const query = `INSERT INTO shop_sessions (token_hash, shop_id) VALUES ($1, $2)`

	_, err := database.Conn(ctx, r.pool).Exec(ctx, query, hex.EncodeToString(tokenHash), shop.ID)
	if err != nil {
		return fmt.Errorf("repository.CreateSession: %w", err)
	}
	return nil
}

func (r *ShopRepository) DeleteSessionByTokenHash(ctx context.Context, tokenHash []byte) error {
	const query = `DELETE FROM shop_sessions WHERE token_hash = $1`

	_, err := r.pool.Exec(ctx, query, hex.EncodeToString(tokenHash))
	if err != nil {
		return fmt.Errorf("repository.DeleteSessionByTokenHash: %w", err)
	}
	return nil
}

func (r *ShopRepository) UpdateShopStatus(ctx context.Context, shopID int, status model.ShopStatus) (bool, error) {
	const query = `UPDATE shops SET status = $1, updated_at = now() WHERE id = $2`

	tag, err := r.pool.Exec(ctx, query, status, shopID)
	if err != nil {
		return false, fmt.Errorf("repository.UpdateShopStatus: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func scanShop(row pgx.Row) (*model.Shop, error) {
	var shop model.Shop

	err := row.Scan(
		&shop.ID,
		&shop.Username,
		&shop.Name,
		&shop.Description,
		&shop.PasswordHash,
		&shop.Email,
		&shop.Status,
		&shop.CreatedAt,
		&shop.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &shop, nil
}
