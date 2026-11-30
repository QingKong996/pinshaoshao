import type { TFunction } from "i18next"
import { describeApiError } from "@/shared/api/errors"

export class PaymentClosedError extends Error {
  constructor() {
    super("payment is closed")
    this.name = "PaymentClosedError"
  }
}

export class CheckoutUnavailableError extends Error {
  constructor() {
    super("checkout URL is unavailable")
    this.name = "CheckoutUnavailableError"
  }
}

export function describeStartPaymentError(
  error: unknown,
  t: TFunction<"payment">,
) {
  if (error instanceof PaymentClosedError) {
    return t("errors.closed")
  }
  if (error instanceof CheckoutUnavailableError) {
    return t("errors.checkoutUnavailable")
  }
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("errors.invalidRequest"),
      401: t("errors.unauthorized"),
      404: t("errors.notFound"),
      409: t("errors.notPayable"),
      500: t("errors.server"),
      502: t("errors.gateway"),
    },
  })
}

export function describeClosePaymentError(
  error: unknown,
  t: TFunction<"payment">,
) {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("errors.invalidRequest"),
      401: t("errors.unauthorized"),
      404: t("errors.notFound"),
      409: t("errors.cannotClose"),
      500: t("errors.server"),
      502: t("errors.gateway"),
    },
  })
}
