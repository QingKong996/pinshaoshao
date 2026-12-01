import type { TFunction } from "i18next"
import { describeApiError } from "@/shared/api/errors"

export function describeAdminError(
  error: unknown,
  t: TFunction<"admin">,
): string {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("errors.invalidQuery"),
      401: t("errors.unauthorized"),
      404: t("errors.notFound"),
      500: t("errors.server"),
    },
  })
}

export function describeAdminLoginError(
  error: unknown,
  t: TFunction<"admin">,
): string {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: t("login.errors.invalidForm"),
      401: t("login.errors.invalidCredentials"),
      500: t("errors.server"),
    },
  })
}
