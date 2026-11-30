import type { TFunction } from "i18next"
import { describeMockStatusError } from "@/mock/shared/errors"

function describeError(
  error: unknown,
  t: TFunction<"mocklogistics">,
  statuses: Partial<Record<number, string>>,
) {
  return describeMockStatusError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses,
  })
}

export function describeCreateShipmentError(
  error: unknown,
  t: TFunction<"mocklogistics">,
) {
  return describeError(error, t, {
    400: t("errors.invalidRequest"),
    409: t("errors.duplicateOrder"),
    500: t("errors.server"),
  })
}

export function describeShipmentError(
  error: unknown,
  t: TFunction<"mocklogistics">,
) {
  return describeError(error, t, {
    400: t("errors.invalidShipment"),
    404: t("errors.notFound"),
    500: t("errors.server"),
  })
}

export function describeShipmentActionError(
  error: unknown,
  t: TFunction<"mocklogistics">,
) {
  return describeError(error, t, {
    400: t("errors.invalidShipment"),
    404: t("errors.notFound"),
    409: t("errors.invalidTransition"),
    500: t("errors.server"),
  })
}

export function describeNotificationError(
  error: unknown,
  t: TFunction<"mocklogistics">,
) {
  return describeError(error, t, {
    400: t("errors.invalidRequest"),
    404: t("errors.notificationNotFound"),
    409: t("errors.notificationNotRetryable"),
    500: t("errors.server"),
  })
}
