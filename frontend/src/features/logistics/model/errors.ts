import type { TFunction } from "i18next"
import { describeApiError } from "@/shared/api/errors"

export function describeShipmentError(
  error: unknown,
  t: TFunction<"logistics">,
) {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("errors.invalidRequest"),
      401: t("errors.unauthorized"),
      404: t("errors.notFound"),
      409: t("errors.notShippable"),
      500: t("errors.server"),
      502: t("errors.provider"),
    },
  })
}
