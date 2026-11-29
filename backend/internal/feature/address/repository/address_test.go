//go:build integration

package repository_test

import (
	"context"
	"testing"

	"pinshaoshao/internal/feature/address/apperr"
	"pinshaoshao/internal/feature/address/model"
)

func TestAddressRepositoryPersistsAndLists(t *testing.T) {
	ctx := context.Background()
	repository := newTestAddressRepository()

	resetAddressDatabase(t)
	user := insertAddressUser(t, "buyer01")

	first, err := repository.Create(ctx, testPool, user.ID, model.Address{
		ReceiverName:    "Alice",
		ReceiverPhone:   "123",
		ShippingAddress: "Shanghai",
		IsDefault:       true,
	})
	if err != nil {
		t.Fatalf("create first address: %v", err)
	}
	second, err := repository.Create(ctx, testPool, user.ID, model.Address{
		ReceiverName:    "Robert",
		ReceiverPhone:   "456",
		ShippingAddress: "Beijing",
	})
	if err != nil {
		t.Fatalf("create second address: %v", err)
	}

	addresses, err := repository.ListByUserID(ctx, user.ID)
	if err != nil {
		t.Fatalf("list addresses: %v", err)
	}
	if len(addresses) != 2 {
		t.Fatalf("address count = %d, want 2", len(addresses))
	}
	if addresses[0].ID != first.ID || !addresses[0].IsDefault {
		t.Fatalf("first address = %+v, want persisted default", addresses[0])
	}
	if addresses[1].ID != second.ID ||
		addresses[1].ReceiverName != second.ReceiverName ||
		addresses[1].ShippingAddress != second.ShippingAddress {
		t.Fatalf("second address = %+v, want persisted fields", addresses[1])
	}
}

func TestAddressRepositoryMutationsAreUserScoped(t *testing.T) {
	ctx := context.Background()
	repository := newTestAddressRepository()

	resetAddressDatabase(t)
	user := insertAddressUser(t, "buyer01")
	otherUser := insertAddressUser(t, "buyer02")

	first, err := repository.Create(ctx, testPool, user.ID, model.Address{
		ReceiverName:    "Alice",
		ReceiverPhone:   "123",
		ShippingAddress: "Shanghai",
		IsDefault:       true,
	})
	if err != nil {
		t.Fatalf("create first address: %v", err)
	}
	second, err := repository.Create(ctx, testPool, user.ID, model.Address{
		ReceiverName:    "Robert",
		ReceiverPhone:   "456",
		ShippingAddress: "Beijing",
	})
	if err != nil {
		t.Fatalf("create second address: %v", err)
	}

	_, err = repository.Update(ctx, testPool, otherUser.ID, first.ID, model.Address{
		ReceiverName:    "Mallory",
		ReceiverPhone:   "000",
		ShippingAddress: "Other",
	})
	requireAddressErrorIs(t, err, apperr.ErrAddressNotFound)
	_, err = repository.SetDefault(ctx, testPool, otherUser.ID, second.ID)
	requireAddressErrorIs(t, err, apperr.ErrAddressNotFound)
	err = repository.Delete(ctx, testPool, otherUser.ID, first.ID)
	requireAddressErrorIs(t, err, apperr.ErrAddressNotFound)

	if err := repository.ClearOtherDefaults(ctx, testPool, user.ID, second.ID); err != nil {
		t.Fatalf("clear other defaults: %v", err)
	}
	updated, err := repository.Update(ctx, testPool, user.ID, second.ID, model.Address{
		ReceiverName:    "Carol",
		ReceiverPhone:   "789",
		ShippingAddress: "Shenzhen",
		IsDefault:       true,
	})
	if err != nil {
		t.Fatalf("update address: %v", err)
	}
	if updated.ReceiverName != "Carol" || !updated.IsDefault {
		t.Fatalf("updated address = %+v", updated)
	}

	selected, err := repository.SetDefault(ctx, testPool, user.ID, second.ID)
	if err != nil {
		t.Fatalf("set default address: %v", err)
	}
	if !selected.IsDefault {
		t.Fatalf("selected address = %+v, want default", selected)
	}

	if err := repository.Delete(ctx, testPool, user.ID, first.ID); err != nil {
		t.Fatalf("delete address: %v", err)
	}
	addresses, err := repository.ListByUserID(ctx, user.ID)
	if err != nil {
		t.Fatalf("list addresses: %v", err)
	}
	if len(addresses) != 1 || addresses[0].ID != second.ID {
		t.Fatalf("addresses = %+v, want only the second address", addresses)
	}
}
