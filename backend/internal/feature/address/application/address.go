package application

import (
	"context"
	"fmt"

	"pinshaoshao/internal/feature/address/domain"
	"pinshaoshao/internal/transaction"
)

type AddressInput struct {
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
	IsDefault       bool
}

type AddressRepository interface {
	ListByUserID(ctx context.Context, userID int) ([]domain.Address, error)
	LockUser(ctx context.Context, userID int) error
	HasAddresses(ctx context.Context, userID int) (bool, error)
	Create(ctx context.Context, userID int, address domain.Address) (*domain.Address, error)
	GetByID(ctx context.Context, userID int, addressID int, forUpdate bool) (*domain.Address, error)
	ClearDefault(ctx context.Context, userID int) error
	ClearOtherDefaults(ctx context.Context, userID int, addressID int) error
	Update(ctx context.Context, userID int, addressID int, address domain.Address) (*domain.Address, error)
	Delete(ctx context.Context, userID int, addressID int) error
	Latest(ctx context.Context, userID int) (*domain.Address, error)
	SetDefault(ctx context.Context, userID int, addressID int) (*domain.Address, error)
}

type AddressService struct {
	addressRepository AddressRepository
	transactor        transaction.Runner
}

func NewAddressService(
	addressRepository AddressRepository,
	transactor transaction.Runner,
) *AddressService {
	return &AddressService{
		addressRepository: addressRepository,
		transactor:        transactor,
	}
}

func (s *AddressService) List(ctx context.Context, userID int) ([]domain.Address, error) {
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
) (*domain.Address, error) {
	address, err := domain.NewAddress(input.ReceiverName, input.ReceiverPhone, input.ShippingAddress, input.IsDefault)
	if err != nil {
		return nil, fmt.Errorf("service.CreateAddress: %w", err)
	}

	var result *domain.Address
	err = s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.addressRepository.LockUser(ctx, userID); err != nil {
			return err
		}
		hasAddresses, err := s.addressRepository.HasAddresses(ctx, userID)
		if err != nil {
			return err
		}
		address.ChooseDefault(hasAddresses)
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
) (*domain.Address, error) {
	if addressID <= 0 {
		return nil, fmt.Errorf("service.UpdateAddress: %w", domain.ErrInvalidAddressID)
	}

	address, err := domain.NewAddress(input.ReceiverName, input.ReceiverPhone, input.ShippingAddress, input.IsDefault)
	if err != nil {
		return nil, fmt.Errorf("service.UpdateAddress: %w", err)
	}

	var result *domain.Address
	err = s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.addressRepository.LockUser(ctx, userID); err != nil {
			return err
		}
		existing, err := s.addressRepository.GetByID(ctx, userID, addressID, true)
		if err != nil {
			return err
		}
		if existing == nil {
			return domain.ErrAddressNotFound
		}
		if address.IsDefault {
			if err := s.addressRepository.ClearOtherDefaults(ctx, userID, addressID); err != nil {
				return err
			}
		}
		existing.Revise(address)
		result, err = s.addressRepository.Update(ctx, userID, addressID, *existing)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("service.UpdateAddress: %w", err)
	}
	return result, nil
}

func (s *AddressService) Delete(ctx context.Context, userID int, addressID int) error {
	if addressID <= 0 {
		return fmt.Errorf("service.DeleteAddress: %w", domain.ErrInvalidAddressID)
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
			return domain.ErrAddressNotFound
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
) (*domain.Address, error) {
	if addressID <= 0 {
		return nil, fmt.Errorf("service.SetDefaultAddress: %w", domain.ErrInvalidAddressID)
	}

	var result *domain.Address
	err := s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.addressRepository.LockUser(ctx, userID); err != nil {
			return err
		}
		address, err := s.addressRepository.GetByID(ctx, userID, addressID, true)
		if err != nil {
			return err
		}
		if address == nil {
			return domain.ErrAddressNotFound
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
