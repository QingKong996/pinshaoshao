package delivery

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrInvalid = errors.New("invalid delivery information")

const (
	maxReceiverNameLen  = 50
	maxReceiverPhoneLen = 32
	MaxAddressLength    = 1000
)

type Info struct {
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
}

func New(receiverName, receiverPhone, shippingAddress string) (Info, error) {
	receiverName = strings.TrimSpace(receiverName)
	receiverPhone = strings.TrimSpace(receiverPhone)
	shippingAddress = strings.TrimSpace(shippingAddress)

	if receiverName == "" || utf8.RuneCountInString(receiverName) > maxReceiverNameLen {
		return Info{}, ErrInvalid
	}
	if receiverPhone == "" || utf8.RuneCountInString(receiverPhone) > maxReceiverPhoneLen {
		return Info{}, ErrInvalid
	}
	if shippingAddress == "" || utf8.RuneCountInString(shippingAddress) > MaxAddressLength {
		return Info{}, ErrInvalid
	}
	return Info{
		ReceiverName:    receiverName,
		ReceiverPhone:   receiverPhone,
		ShippingAddress: shippingAddress,
	}, nil
}
