package domain

import (
	"time"

	"pinshaoshao/internal/delivery"
)

type Address struct {
	ID              int
	UserID          int
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
	IsDefault       bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func NewAddress(receiverName, receiverPhone, shippingAddress string, isDefault bool) (Address, error) {
	info, err := delivery.New(receiverName, receiverPhone, shippingAddress)
	if err != nil {
		return Address{}, ErrInvalidAddress
	}
	return Address{
		ReceiverName:    info.ReceiverName,
		ReceiverPhone:   info.ReceiverPhone,
		ShippingAddress: info.ShippingAddress,
		IsDefault:       isDefault,
	}, nil
}

func (a *Address) ChooseDefault(hasAddresses bool) {
	a.IsDefault = a.IsDefault || !hasAddresses
}

func (a *Address) Revise(revision Address) {
	a.ReceiverName = revision.ReceiverName
	a.ReceiverPhone = revision.ReceiverPhone
	a.ShippingAddress = revision.ShippingAddress
	a.IsDefault = a.IsDefault || revision.IsDefault
}
