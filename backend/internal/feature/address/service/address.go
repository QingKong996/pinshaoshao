package service

import (
	"context"
	"fmt"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/delivery"
	"pinshaoshao/internal/feature/address/apperr"
	"pinshaoshao/internal/feature/address/model"
)

type AddressInput struct {
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
	IsDefault       bool
}

type AddressRepository interface {
	ListByUserID(ctx context.Context, userID int) ([]model.Address, error)
	LockUser(ctx context.Context, userID int) error
	HasAddresses(ctx context.Context, userID int) (bool, error)
	Create(ctx context.Context, userID int, address model.Address) (*model.Address, error)
	GetByID(ctx context.Context, userID int, addressID int, forUpdate bool) (*model.Address, error)
	ClearDefault(ctx context.Context, userID int) error
	ClearOtherDefaults(ctx context.Context, userID int, addressID int) error
	Update(ctx context.Context, userID int, addressID int, address model.Address) (*model.Address, error)
	Delete(ctx context.Context, userID int, addressID int) error
	Latest(ctx context.Context, userID int) (*model.Address, error)
	SetDefault(ctx context.Context, userID int, addressID int) (*model.Address, error)
}

type AddressService struct {
	addressRepository AddressRepository
	transactor        database.TxManager
}

func NewAddressService(
	addressRepository AddressRepository,
	transactor database.TxManager,
) *AddressService {
	return &AddressService{
		addressRepository: addressRepository,
		transactor:        transactor,
	}
}

func (s *AddressService) List(ctx context.Context, userID int) ([]model.Address, error) {
	addresses, err := s.addressRepository.ListByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("service.ListAddresses: %w", err)
	}
	return addresses, nil
}

func (s *AddressService) Create(
	ctx context.Context,
	userID int,
	input AddressInput,
) (*model.Address, error) {
	address, err := normalizeAddress(input)
	if err != nil {
		return nil, fmt.Errorf("service.CreateAddress: %w", err)
	}

	var result *model.Address
	err = s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.addressRepository.LockUser(ctx, userID); err != nil {
			return err
		}
		hasAddresses, err := s.addressRepository.HasAddresses(ctx, userID)
		if err != nil {
			return err
		}
		address.IsDefault = address.IsDefault || !hasAddresses
		if address.IsDefault {
			if err := s.addressRepository.ClearDefault(ctx, userID); err != nil {
				return err
			}
		}
		result, err = s.addressRepository.Create(ctx, userID, address)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("service.CreateAddress: %w", err)
	}
	return result, nil
}

func (s *AddressService) Update(
	ctx context.Context,
	userID int,
	addressID int,
	input AddressInput,
) (*model.Address, error) {
	if addressID <= 0 {
		return nil, fmt.Errorf("service.UpdateAddress: %w", apperr.ErrInvalidAddressID)
	}

	address, err := normalizeAddress(input)
	if err != nil {
		return nil, fmt.Errorf("service.UpdateAddress: %w", err)
	}

	var result *model.Address
	err = s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.addressRepository.LockUser(ctx, userID); err != nil {
			return err
		}
		existing, err := s.addressRepository.GetByID(ctx, userID, addressID, true)
		if err != nil {
			return err
		}
		if existing == nil {
			return apperr.ErrAddressNotFound
		}
		if address.IsDefault {
			if err := s.addressRepository.ClearOtherDefaults(ctx, userID, addressID); err != nil {
				return err
			}
		} else if existing.IsDefault {
			// Preserve the invariant that a user with addresses always has a default.
			address.IsDefault = true
		}
		result, err = s.addressRepository.Update(ctx, userID, addressID, address)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("service.UpdateAddress: %w", err)
	}
	return result, nil
}

func (s *AddressService) Delete(ctx context.Context, userID int, addressID int) error {
	if addressID <= 0 {
		return fmt.Errorf("service.DeleteAddress: %w", apperr.ErrInvalidAddressID)
	}

	err := s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.addressRepository.LockUser(ctx, userID); err != nil {
			return err
		}
		address, err := s.addressRepository.GetByID(ctx, userID, addressID, true)
		if err != nil {
			return err
		}
		if address == nil {
			return apperr.ErrAddressNotFound
		}
		if err := s.addressRepository.Delete(ctx, userID, addressID); err != nil {
			return err
		}
		if !address.IsDefault {
			return nil
		}
		next, err := s.addressRepository.Latest(ctx, userID)
		if err != nil || next == nil {
			return err
		}
		_, err = s.addressRepository.SetDefault(ctx, userID, next.ID)
		return err
	})
	if err != nil {
		return fmt.Errorf("service.DeleteAddress: %w", err)
	}
	return nil
}

func (s *AddressService) SetDefault(
	ctx context.Context,
	userID int,
	addressID int,
) (*model.Address, error) {
	if addressID <= 0 {
		return nil, fmt.Errorf("service.SetDefaultAddress: %w", apperr.ErrInvalidAddressID)
	}

	var result *model.Address
	err := s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.addressRepository.LockUser(ctx, userID); err != nil {
			return err
		}
		address, err := s.addressRepository.GetByID(ctx, userID, addressID, true)
		if err != nil {
			return err
		}
		if address == nil {
			return apperr.ErrAddressNotFound
		}
		if err := s.addressRepository.ClearOtherDefaults(ctx, userID, addressID); err != nil {
			return err
		}
		result, err = s.addressRepository.SetDefault(ctx, userID, addressID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("service.SetDefaultAddress: %w", err)
	}
	return result, nil
}

func normalizeAddress(input AddressInput) (model.Address, error) {
	info, err := delivery.New(input.ReceiverName, input.ReceiverPhone, input.ShippingAddress)
	if err != nil {
		return model.Address{}, apperr.ErrInvalidAddress
	}

	return model.Address{
		ReceiverName:    info.ReceiverName,
		ReceiverPhone:   info.ReceiverPhone,
		ShippingAddress: info.ShippingAddress,
		IsDefault:       input.IsDefault,
	}, nil
}
