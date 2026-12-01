//go:build integration

package infrastructure_test

import (
	"context"
	shopinfra "pinshaoshao/internal/feature/shop/infrastructure"
	"testing"

	"pinshaoshao/internal/feature/shop/domain"
)

func TestShopRepositoryCreateShop(t *testing.T) {
	ctx := context.Background()
	shopRepository := shopinfra.NewShopRepository(testPool)

	t.Run("creates an active shop", func(t *testing.T) {
		resetDatabase(t)

		shop := &domain.Shop{
			Username:     postgresShopUsername,
			PasswordHash: testShopPassword,
			Email:        postgresShopEmail,
		}
		if err := shopRepository.CreateShop(ctx, shop); err != nil {
			t.Fatalf("create shop: %v", err)
		}
		if shop.ID == 0 {
			t.Fatal("shop ID was not assigned")
		}

		got, err := shopRepository.GetShopByUsername(ctx, postgresShopUsername)
		if err != nil {
			t.Fatalf("get shop: %v", err)
		}
		if got.ID != shop.ID || got.Username != shop.Username {
			t.Fatalf("shop = %+v, want %+v", got, shop)
		}
		if got.PasswordHash != testShopPassword {
			t.Fatalf("password hash = %q, want %q", got.PasswordHash, testShopPassword)
		}
		if got.Email != postgresShopEmail {
			t.Fatalf("email = %q, want %q", got.Email, postgresShopEmail)
		}
		if got.Status != domain.ShopStatusActive {
			t.Fatalf("status = %q, want %q", got.Status, domain.ShopStatusActive)
		}
		if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
			t.Fatalf("timestamps are not set: %+v", got)
		}
	})

	t.Run("rejects a duplicate username", func(t *testing.T) {
		resetDatabase(t)
		insertShop(t)

		err := shopRepository.CreateShop(ctx, &domain.Shop{
			Username:     postgresShopUsername,
			PasswordHash: testShopPassword,
			Email:        "another@example.com",
		})
		requireErrorIs(t, err, domain.ErrShopUsernameTaken)
	})

	t.Run("rejects a duplicate email", func(t *testing.T) {
		resetDatabase(t)
		insertShop(t)

		err := shopRepository.CreateShop(ctx, &domain.Shop{
			Username:     "shop02",
			PasswordHash: testShopPassword,
			Email:        postgresShopEmail,
		})
		requireErrorIs(t, err, domain.ErrShopEmailTaken)
	})

	t.Run("returns not found for an unknown username", func(t *testing.T) {
		resetDatabase(t)

		_, err := shopRepository.GetShopByUsername(ctx, postgresShopUsername)
		requireErrorIs(t, err, domain.ErrShopNotFound)
	})
}

func TestShopRepositorySessions(t *testing.T) {
	ctx := context.Background()
	shopRepository := shopinfra.NewShopRepository(testPool)

	t.Run("creates and resolves a session", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)
		tokenHash := []byte("shop-session-token")

		if err := shopRepository.CreateSession(ctx, shop, tokenHash); err != nil {
			t.Fatalf("create session: %v", err)
		}

		got, err := shopRepository.GetShopBySessionTokenHash(ctx, tokenHash)
		if err != nil {
			t.Fatalf("get shop by session: %v", err)
		}
		if got.ID != shop.ID {
			t.Fatalf("shop ID = %d, want %d", got.ID, shop.ID)
		}
	})

	t.Run("rejects an unknown session", func(t *testing.T) {
		resetDatabase(t)

		_, err := shopRepository.GetShopBySessionTokenHash(ctx, []byte("unknown-token"))
		requireErrorIs(t, err, domain.ErrInvalidShopSession)
	})

	t.Run("rejects an expired session", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)
		tokenHash := []byte("expired-session-token")

		if err := shopRepository.CreateSession(ctx, shop, tokenHash); err != nil {
			t.Fatalf("create session: %v", err)
		}
		if _, err := testPool.Exec(ctx, `UPDATE shop_sessions SET expires_at = now() - INTERVAL '1 hour'`); err != nil {
			t.Fatalf("expire session: %v", err)
		}

		_, err := shopRepository.GetShopBySessionTokenHash(ctx, tokenHash)
		requireErrorIs(t, err, domain.ErrInvalidShopSession)
	})

	t.Run("deletes a session", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)
		tokenHash := []byte("deleted-session-token")

		if err := shopRepository.CreateSession(ctx, shop, tokenHash); err != nil {
			t.Fatalf("create session: %v", err)
		}
		if err := shopRepository.DeleteSessionByTokenHash(ctx, tokenHash); err != nil {
			t.Fatalf("delete session: %v", err)
		}

		_, err := shopRepository.GetShopBySessionTokenHash(ctx, tokenHash)
		requireErrorIs(t, err, domain.ErrInvalidShopSession)
	})
}

func TestShopRepositoryProfile(t *testing.T) {
	ctx := context.Background()
	shopRepository := shopinfra.NewShopRepository(testPool)

	t.Run("returns and updates the shop profile", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)

		original, err := shopRepository.GetShopByID(ctx, shop.ID)
		if err != nil {
			t.Fatalf("get shop by ID: %v", err)
		}
		if original.Username != shop.Username || original.Email != shop.Email {
			t.Fatalf("shop = %+v, want persisted account fields", original)
		}

		updated, err := shopRepository.UpdateShopProfile(ctx, &domain.Shop{
			ID:          shop.ID,
			Name:        "Updated Shop",
			Description: "Updated description",
		})
		if err != nil {
			t.Fatalf("update shop profile: %v", err)
		}
		if updated.Name != "Updated Shop" || updated.Description != "Updated description" {
			t.Fatalf("shop = %+v, want updated profile fields", updated)
		}
		if updated.Username != shop.Username || updated.Email != shop.Email {
			t.Fatalf("shop = %+v, want preserved account fields", updated)
		}

		persisted, err := shopRepository.GetShopByID(ctx, shop.ID)
		if err != nil {
			t.Fatalf("get updated shop: %v", err)
		}
		if persisted.Name != "Updated Shop" || persisted.Description != "Updated description" {
			t.Fatalf("shop = %+v, want persisted profile fields", persisted)
		}
	})

	t.Run("returns not found for an unknown shop", func(t *testing.T) {
		resetDatabase(t)

		_, err := shopRepository.GetShopByID(ctx, 404)
		requireErrorIs(t, err, domain.ErrShopNotFound)

		_, err = shopRepository.UpdateShopProfile(ctx, &domain.Shop{ID: 404, Name: "Unknown"})
		requireErrorIs(t, err, domain.ErrShopNotFound)
	})
}
