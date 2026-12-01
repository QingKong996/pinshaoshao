package application

import (
	"errors"
	"strings"

	"pinshaoshao/internal/feature/order/application/paymentport"
	"pinshaoshao/internal/feature/payment/domain"

	"github.com/google/uuid"
)

func parsePaymentNo(value string) (string, error) {
	parsed, err := parseUUID(value)
	if err != nil {
		return "", domain.ErrInvalidPaymentNo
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
	payment *domain.Payment,
	result *ProviderPaymentResult,
) error {
	if result == nil {
		return domain.ErrPaymentProviderInvalid
	}
	providerPaymentNo, err := parseUUID(result.PaymentNo)
	status := strings.ToLower(strings.TrimSpace(result.Status))
	if err != nil ||
		(payment.ProviderTransactionID != nil && providerPaymentNo != *payment.ProviderTransactionID) ||
		strings.TrimSpace(result.MerchantNo) != payment.PaymentNo ||
		result.AmountCents != payment.AmountCents ||
		strings.ToUpper(strings.TrimSpace(result.Currency)) != domain.CurrencyCNY {
		return domain.ErrPaymentProviderInvalid
	}
	switch status {
	case providerPendingStatus:
		if strings.TrimSpace(result.CheckoutURL) == "" {
			return domain.ErrPaymentProviderInvalid
		}
	case providerPaidStatus:
		if result.PaidAt.IsZero() {
			return domain.ErrPaymentProviderInvalid
		}
		result.PaidAt = result.PaidAt.UTC()
	case providerClosedStatus:
	default:
		return domain.ErrPaymentProviderInvalid
	}
	result.PaymentNo = providerPaymentNo
	result.Status = status
	result.Currency = domain.CurrencyCNY
	return nil
}

func validateProviderLookupResult(
	paymentNo string,
	expectedProviderTransactionID string,
	amountCents int64,
	result *ProviderPaymentResult,
) error {
	if result == nil {
		return domain.ErrPaymentProviderInvalid
	}
	providerPaymentNo, err := parseUUID(result.PaymentNo)
	if err != nil ||
		(expectedProviderTransactionID != "" && providerPaymentNo != expectedProviderTransactionID) ||
		strings.TrimSpace(result.MerchantNo) != paymentNo ||
		result.AmountCents != amountCents ||
		strings.ToUpper(strings.TrimSpace(result.Currency)) != domain.CurrencyCNY {
		return domain.ErrPaymentProviderInvalid
	}

	result.PaymentNo = providerPaymentNo
	result.Status = strings.ToLower(strings.TrimSpace(result.Status))
	result.Currency = domain.CurrencyCNY
	if result.Status != providerPendingStatus &&
		result.Status != providerPaidStatus &&
		result.Status != providerClosedStatus {
		return domain.ErrPaymentProviderInvalid
	}
	if result.Status == providerPaidStatus && result.PaidAt.IsZero() {
		return domain.ErrPaymentProviderInvalid
	}
	if result.Status == providerPaidStatus {
		result.PaidAt = result.PaidAt.UTC()
	}
	return nil
}

func isMissingLocalRecordError(err error) bool {
	return errors.Is(err, domain.ErrPaymentNotFound) ||
		errors.Is(err, domain.ErrOrderNotFound)
}

func mapOrderError(err error) error {
	if errors.Is(err, paymentport.ErrOrderNotFound) {
		return domain.ErrOrderNotFound
	}
	return err
}
