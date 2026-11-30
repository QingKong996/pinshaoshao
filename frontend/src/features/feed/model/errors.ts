import type { TFunction } from "i18next"
import { describeApiError } from "@/shared/api/errors"

export function describeFeedError(
  error: unknown,
  t: TFunction<"feed">,
): string {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("errors.invalidQuery"),
      401: t("errors.unauthorized"),
      500: t("errors.server"),
    },
  })
}

export function describeProductError(
  error: unknown,
  t: TFunction<"feed">,
): string {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("errors.invalidProduct"),
      401: t("errors.unauthorized"),
      404: t("errors.productNotFound"),
      500: t("errors.server"),
    },
  })
}

export function describeProductActionError(
  error: unknown,
  t: TFunction<"feed">,
): string {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("errors.invalidCartItem"),
      401: t("errors.unauthorized"),
      404: t("errors.unavailable"),
      409: t("errors.unavailable"),
      500: t("errors.server"),
    },
  })
}
