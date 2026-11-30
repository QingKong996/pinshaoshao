import type { TFunction } from "i18next"
import { ApiError } from "@/shared/api/client"
import { describeApiError } from "@/shared/api/errors"

export const MERCHANT_ORDER_NOT_FOUND_ERROR = new ApiError(
  404,
  "merchant order not found",
)

export function describeMerchantOrderError(
  error: unknown,
  t: TFunction<"console">,
): string {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      401: t("errors.unauthorized"),
      403: t("errors.banned"),
      404: t("errors.notFound"),
      500: t("errors.server"),
    },
  })
}
