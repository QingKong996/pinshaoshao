import type { TFunction } from "i18next"
import { ApiError } from "@/shared/api/client"
import { describeApiError } from "@/shared/api/errors"

export function describeCheckoutError(
  error: unknown,
  t: TFunction<"order">,
): string {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("errors.invalidCheckout"),
      401: t("errors.unauthorized"),
      409: t("errors.checkoutConflict"),
      500: t("errors.server"),
    },
  })
}

export function isCheckoutConflict(error: unknown): boolean {
  return error instanceof ApiError && error.status === 409
}

export function describeOrderError(
  error: unknown,
  t: TFunction<"order">,
): string {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("errors.invalidOrder"),
      401: t("errors.unauthorized"),
      404: t("errors.notFound"),
      409: t("errors.cannotCancel"),
      500: t("errors.server"),
    },
  })
}
