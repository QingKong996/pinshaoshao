import type { TFunction } from "i18next"
import { describeMockStatusError } from "@/mock/shared/errors"

function describeError(
  error: unknown,
  t: TFunction<"mockpayment">,
  statuses: Partial<Record<number, string>>,
) {
  return describeMockStatusError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses,
  })
}

export function describeCreatePaymentError(
  error: unknown,
  t: TFunction<"mockpayment">,
) {
  return describeError(error, t, {
    400: t("errors.invalidRequest"),
    409: t("errors.duplicateOrder"),
    500: t("errors.server"),
  })
}

export function describePaymentError(
  error: unknown,
  t: TFunction<"mockpayment">,
) {
  return describeError(error, t, {
    400: t("errors.invalidPayment"),
    404: t("errors.notFound"),
    410: t("errors.expired"),
    500: t("errors.server"),
  })
}

export function describeClosePaymentError(
  error: unknown,
  t: TFunction<"mockpayment">,
) {
  return describeError(error, t, {
    404: t("errors.notFound"),
    409: t("errors.notClosable"),
    500: t("errors.server"),
  })
}

export function describeNotificationError(
  error: unknown,
  t: TFunction<"mockpayment">,
) {
  return describeError(error, t, {
    404: t("errors.notificationNotFound"),
    409: t("errors.notificationNotRetryable"),
    500: t("errors.server"),
  })
}
