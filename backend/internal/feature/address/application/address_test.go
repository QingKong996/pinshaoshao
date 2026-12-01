package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"pinshaoshao/internal/feature/address/domain"

	"pinshaoshao/internal/feature/address/application"
)

type fakeAddressRepository struct {
	listFn       func(context.Context, int) ([]domain.Address, error)
	hasFn        func(context.Context, int) (bool, error)
	createFn     func(context.Context, int, domain.Address) (*domain.Address, error)
	getFn        func(context.Context, int, int, bool) (*domain.Address, error)
	updateFn     func(context.Context, int, int, domain.Address) (*domain.Address, error)
	deleteFn     func(context.Context, int, int) error
	latestFn     func(context.Context, int) (*domain.Address, error)
	setDefaultFn func(context.Context, int, int) (*domain.Address, error)
}

func (f fakeAddressRepository) ListByUserID(ctx context.Context, userID int) ([]domain.Address, error) {
	if f.listFn == nil {
		return nil, nil
	}
	return f.listFn(ctx, userID)
}

func (f fakeAddressRepository) LockUser(context.Context, int) error {
	return nil
}

func (f fakeAddressRepository) HasAddresses(ctx context.Context, userID int) (bool, error) {
	if f.hasFn == nil {
		return false, nil
	}
	return f.hasFn(ctx, userID)
}

func (f fakeAddressRepository) Create(ctx context.Context, userID int, address domain.Address) (*domain.Address, error) {
	if f.createFn == nil {
		return nil, nil
	}
	return f.createFn(ctx, userID, address)
}

func (f fakeAddressRepository) GetByID(ctx context.Context, userID int, addressID int, forUpdate bool) (*domain.Address, error) {
	if f.getFn == nil {
		return &domain.Address{ID: addressID, UserID: userID}, nil
	}
	return f.getFn(ctx, userID, addressID, forUpdate)
}

func (f fakeAddressRepository) ClearDefault(context.Context, int) error {
	return nil
}

func (f fakeAddressRepository) ClearOtherDefaults(context.Context, int, int) error {
	return nil
}

func (f fakeAddressRepository) Update(ctx context.Context, userID int, addressID int, address domain.Address) (*domain.Address, error) {
	if f.updateFn == nil {
		return nil, nil
	}
	return f.updateFn(ctx, userID, addressID, address)
}

func (f fakeAddressRepository) Delete(ctx context.Context, userID int, addressID int) error {
	if f.deleteFn == nil {
		return nil
	}
	return f.deleteFn(ctx, userID, addressID)
}

func (f fakeAddressRepository) Latest(ctx context.Context, userID int) (*domain.Address, error) {
	if f.latestFn == nil {
		return nil, nil
	}
	return f.latestFn(ctx, userID)
}

func (f fakeAddressRepository) SetDefault(ctx context.Context, userID int, addressID int) (*domain.Address, error) {
	if f.setDefaultFn == nil {
		return nil, nil
	}
	return f.setDefaultFn(ctx, userID, addressID)
}

type noopTransactor struct{}

func (noopTransactor) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func TestAddressServiceCreateNormalizesInput(t *testing.T) {
	ctx := context.Background()
	want := &domain.Address{ID: 1, ReceiverName: "Alice"}
	addressService := application.NewAddressService(fakeAddressRepository{
		createFn: func(_ context.Context, userID int, address domain.Address) (*domain.Address, error) {
			if userID != 7 {
				t.Fatalf("user id = %d, want 7", userID)
			}
			if address.ReceiverName != "Alice" ||
				address.ReceiverPhone != "13800138000" ||
				address.ShippingAddress != "Shanghai" ||
				!address.IsDefault {
				t.Fatalf("address = %+v, want trimmed values and default", address)
			}
			return want, nil
		},
	}, noopTransactor{})

	got, err := addressService.Create(ctx, 7, application.AddressInput{
		ReceiverName:    " Alice ",
		ReceiverPhone:   " 13800138000 ",
		ShippingAddress: " Shanghai ",
		IsDefault:       true,
	})
	if err != nil {
		t.Fatalf("create address: %v", err)
	}
	if got != want {
		t.Fatalf("address = %+v, want %+v", got, want)
	}
}

func TestAddressServiceRejectsInvalidInput(t *testing.T) {
	addressService := application.NewAddressService(fakeAddressRepository{}, noopTransactor{})

	tests := []struct {
		name  string
		input application.AddressInput
	}{
		{name: "blank recipient", input: application.AddressInput{ReceiverPhone: "123", ShippingAddress: "Shanghai"}},
		{name: "blank phone", input: application.AddressInput{ReceiverName: "Alice", ShippingAddress: "Shanghai"}},
		{name: "blank address", input: application.AddressInput{ReceiverName: "Alice", ReceiverPhone: "123"}},
		{name: "long recipient", input: application.AddressInput{ReceiverName: strings.Repeat("a", 51), ReceiverPhone: "123", ShippingAddress: "Shanghai"}},
		{name: "long phone", input: application.AddressInput{ReceiverName: "Alice", ReceiverPhone: strings.Repeat("1", 33), ShippingAddress: "Shanghai"}},
		{name: "long address", input: application.AddressInput{ReceiverName: "Alice", ReceiverPhone: "123", ShippingAddress: strings.Repeat("a", 1001)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := addressService.Create(context.Background(), 7, tt.input)
			requireAddressErrorIs(t, err, domain.ErrInvalidAddress)
		})
	}
}

func TestAddressServiceRepositoryOperations(t *testing.T) {
	ctx := context.Background()
	address := &domain.Address{ID: 3, IsDefault: true}

	t.Run("lists addresses", func(t *testing.T) {
		addressService := application.NewAddressService(fakeAddressRepository{
			listFn: func(context.Context, int) ([]domain.Address, error) {
				return []domain.Address{*address}, nil
			},
		}, noopTransactor{})

		got, err := addressService.List(ctx, 7)
		if err != nil {
			t.Fatalf("list addresses: %v", err)
		}
		if len(got) != 1 || got[0].ID != address.ID {
			t.Fatalf("addresses = %+v", got)
		}
	})

	t.Run("updates an owned address", func(t *testing.T) {
		addressService := application.NewAddressService(fakeAddressRepository{
			updateFn: func(_ context.Context, userID int, addressID int, input domain.Address) (*domain.Address, error) {
				if userID != 7 || addressID != 3 || input.ReceiverName != "Alice" {
					t.Fatalf("update args = %d/%d/%+v", userID, addressID, input)
				}
				return address, nil
			},
		}, noopTransactor{})

		got, err := addressService.Update(ctx, 7, 3, application.AddressInput{
			ReceiverName:    "Alice",
			ReceiverPhone:   "123",
			ShippingAddress: "Shanghai",
		})
		if err != nil {
			t.Fatalf("update address: %v", err)
		}
		if got != address {
			t.Fatalf("address = %+v, want %+v", got, address)
		}
	})

	t.Run("preserves default when updating default address with is_default false", func(t *testing.T) {
		addressService := application.NewAddressService(fakeAddressRepository{
			getFn: func(_ context.Context, userID int, addressID int, _ bool) (*domain.Address, error) {
				return &domain.Address{ID: addressID, UserID: userID, IsDefault: true}, nil
			},
			updateFn: func(_ context.Context, _ int, _ int, input domain.Address) (*domain.Address, error) {
				if !input.IsDefault {
					t.Fatal("expected IsDefault to remain true")
				}
				return &domain.Address{ID: 3, IsDefault: input.IsDefault}, nil
			},
		}, noopTransactor{})

		got, err := addressService.Update(ctx, 7, 3, application.AddressInput{
			ReceiverName:    "Alice",
			ReceiverPhone:   "123",
			ShippingAddress: "Shanghai",
			IsDefault:       false,
		})
		if err != nil {
			t.Fatalf("update address: %v", err)
		}
		if !got.IsDefault {
			t.Fatal("expected updated default address to stay default")
		}
	})

	t.Run("deletes an address", func(t *testing.T) {
		addressService := application.NewAddressService(fakeAddressRepository{
			deleteFn: func(_ context.Context, userID int, addressID int) error {
				if userID != 7 || addressID != 3 {
					t.Fatalf("delete args = %d/%d", userID, addressID)
				}
				return nil
			},
		}, noopTransactor{})

		if err := addressService.Delete(ctx, 7, 3); err != nil {
			t.Fatalf("delete address: %v", err)
		}
	})

	t.Run("sets the default address", func(t *testing.T) {
		addressService := application.NewAddressService(fakeAddressRepository{
			setDefaultFn: func(context.Context, int, int) (*domain.Address, error) {
				return address, nil
			},
		}, noopTransactor{})

		got, err := addressService.SetDefault(ctx, 7, 3)
		if err != nil {
			t.Fatalf("set default address: %v", err)
		}
		if got != address {
			t.Fatalf("address = %+v, want %+v", got, address)
		}
	})

	t.Run("rejects invalid ids", func(t *testing.T) {
		addressService := application.NewAddressService(fakeAddressRepository{}, noopTransactor{})

		_, err := addressService.Update(ctx, 7, 0, application.AddressInput{})
		requireAddressErrorIs(t, err, domain.ErrInvalidAddressID)
		err = addressService.Delete(ctx, 7, 0)
		requireAddressErrorIs(t, err, domain.ErrInvalidAddressID)
		_, err = addressService.SetDefault(ctx, 7, 0)
		requireAddressErrorIs(t, err, domain.ErrInvalidAddressID)
	})

	t.Run("preserves repository failures", func(t *testing.T) {
		dbErr := errors.New("database is down")
		addressService := application.NewAddressService(fakeAddressRepository{
			listFn: func(context.Context, int) ([]domain.Address, error) {
				return nil, dbErr
			},
		}, noopTransactor{})

		_, err := addressService.List(ctx, 7)
		requireAddressErrorIs(t, err, dbErr)
	})
}

func requireAddressErrorIs(t *testing.T, err, target error) {
	t.Helper()

	if !errors.Is(err, target) {
		t.Fatalf("error = %v, want %v", err, target)
	}
}
