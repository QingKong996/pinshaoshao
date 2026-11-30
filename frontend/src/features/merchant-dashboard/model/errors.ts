import type { TFunction } from "i18next"
import { describeApiError } from "@/shared/api/errors"

export function describeDashboardError(
  error: unknown,
  translate: TFunction<"console">,
) {
  return describeApiError(error, {
    unknown: translate("errors.unknown"),
    network: translate("errors.network"),
    statuses: {
      401: translate("errors.unauthorized"),
      403: translate("errors.banned"),
      404: translate("errors.notFound"),
      500: translate("errors.server"),
    },
  })
}
