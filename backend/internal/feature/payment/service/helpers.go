package service

import (
	"errors"
	"strings"

	"pinshaoshao/internal/feature/order/paymentport"
	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/model"

	"github.com/google/uuid"
)

func parsePaymentNo(value string) (string, error) {
	parsed, err := parseUUID(value)
	if err != nil {
		return "", apperr.ErrInvalidPaymentNo
	}
	return parsed, nil
}

func parseUUID(value string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil {
		return "", err
	}
	if parsed == uuid.Nil {
		return "", errors.New("nil uuid")
	}
	return parsed.String(), nil
}

func validateProviderResult(
	payment *model.Payment,
	result *model.ProviderPaymentResult,
) error {
	if result == nil {
		return apperr.ErrPaymentProviderInvalid
	}
	providerPaymentNo, err := parseUUID(result.PaymentNo)
	status := strings.ToLower(strings.TrimSpace(result.Status))
	if err != nil ||
		(payment.ProviderTransactionID != nil && providerPaymentNo != *payment.ProviderTransactionID) ||
		strings.TrimSpace(result.MerchantNo) != payment.PaymentNo ||
		result.AmountCents != payment.AmountCents ||
		strings.ToUpper(strings.TrimSpace(result.Currency)) != model.CurrencyCNY {
		return apperr.ErrPaymentProviderInvalid
	}
	switch status {
	case providerPendingStatus:
		if strings.TrimSpace(result.CheckoutURL) == "" {
			return apperr.ErrPaymentProviderInvalid
		}
	case providerPaidStatus:
		if result.PaidAt.IsZero() {
			return apperr.ErrPaymentProviderInvalid
		}
		result.PaidAt = result.PaidAt.UTC()
	case providerClosedStatus:
	default:
		return apperr.ErrPaymentProviderInvalid
	}
	result.PaymentNo = providerPaymentNo
	result.Status = status
	result.Currency = model.CurrencyCNY
	return nil
}

func validateProviderLookupResult(
	paymentNo string,
	expectedProviderTransactionID string,
	amountCents int64,
	result *model.ProviderPaymentResult,
) error {
	if result == nil {
		return apperr.ErrPaymentProviderInvalid
	}
	providerPaymentNo, err := parseUUID(result.PaymentNo)
	if err != nil ||
		(expectedProviderTransactionID != "" && providerPaymentNo != expectedProviderTransactionID) ||
		strings.TrimSpace(result.MerchantNo) != paymentNo ||
		result.AmountCents != amountCents ||
		strings.ToUpper(strings.TrimSpace(result.Currency)) != model.CurrencyCNY {
		return apperr.ErrPaymentProviderInvalid
	}

	result.PaymentNo = providerPaymentNo
	result.Status = strings.ToLower(strings.TrimSpace(result.Status))
	result.Currency = model.CurrencyCNY
	if result.Status != providerPendingStatus &&
		result.Status != providerPaidStatus &&
		result.Status != providerClosedStatus {
		return apperr.ErrPaymentProviderInvalid
	}
	if result.Status == providerPaidStatus && result.PaidAt.IsZero() {
		return apperr.ErrPaymentProviderInvalid
	}
	if result.Status == providerPaidStatus {
		result.PaidAt = result.PaidAt.UTC()
	}
	return nil
}

func isMissingLocalRecordError(err error) bool {
	return errors.Is(err, apperr.ErrPaymentNotFound) ||
		errors.Is(err, apperr.ErrOrderNotFound)
}

func mapOrderError(err error) error {
	if errors.Is(err, paymentport.ErrOrderNotFound) {
		return apperr.ErrOrderNotFound
	}
	return err
}
