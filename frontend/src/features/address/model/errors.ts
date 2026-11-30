import type { TFunction } from "i18next"
import { describeApiError } from "@/shared/api/errors"

export function describeAddressError(
  error: unknown,
  t: TFunction<"address">,
): string {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("errors.invalid"),
      401: t("errors.unauthorized"),
      404: t("errors.notFound"),
      500: t("errors.server"),
    },
  })
}
