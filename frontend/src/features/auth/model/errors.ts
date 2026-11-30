import type { TFunction } from "i18next"
import { describeApiError } from "@/shared/api/errors"

export type AuthAction = "login" | "register"
export type AuthAudience = "user" | "merchant"

export function describeAuthError(
  error: unknown,
  action: AuthAction,
  audience: AuthAudience,
  t: TFunction,
): string {
  return describeApiError(error, {
    unknown: t("auth:errors.unknown"),
    network: t("auth:errors.network"),
    fallback: t("auth:errors.requestFailed"),
    statuses: {
      400: t("auth:errors.invalidForm"),
      401: t("auth:errors.invalidCredentials"),
      403: t(
        audience === "merchant"
          ? "auth:errors.shopBanned"
          : "auth:errors.accountBanned",
      ),
      409: t(
        action === "register"
          ? "auth:errors.usernameOrEmailTaken"
          : "auth:errors.conflict",
      ),
      500: t("auth:errors.serverError"),
    },
  })
}
