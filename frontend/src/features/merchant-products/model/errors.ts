import type { TFunction } from "i18next"
import { ApiError } from "@/shared/api/client"
import { describeApiError } from "@/shared/api/errors"

export const PRODUCT_NOT_FOUND_ERROR = new ApiError(404, "product not found")

export function isInventoryVersionConflict(error: unknown) {
  return error instanceof ApiError && error.status === 409 &&
    error.message === "inventory version conflict"
}

const INVALID_INPUT_KEYS = {
  "invalid product sku specs": "errors.productSKUSpecs",
  "product sku specs must have the same keys as the product's existing skus": "errors.productSKUSpecsMismatch",
  "invalid product sku price": "skuForm.errors.priceTooLarge",
} as const

const CONFLICT_KEYS = {
  "category name already exists": "errors.categoryNameTaken",
  "inventory version conflict": "errors.inventoryVersionConflict",
  "total stock must not be below frozen stock": "errors.inventoryBelowFrozen",
  "product sku still has inventory": "errors.skuHasInventory",
  "product sku with the same specs already exists": "errors.productSKUAlreadyExists",
  "product still has inventory": "errors.productHasInventory",
} as const

export function describeConsoleError(
  error: unknown,
  t: TFunction<"console">,
): string {
  return describeApiError(error, {
    unknown: t("errors.unknown"),
    network: t("errors.network"),
    statuses: {
      400: (apiError) => {
        const key = INVALID_INPUT_KEYS[apiError.message as keyof typeof INVALID_INPUT_KEYS]
        return key ? t(key) : undefined
      },
      401: t("errors.unauthorized"),
      403: t("errors.banned"),
      404: t("errors.notFound"),
      409: (apiError) => {
        const key =
          CONFLICT_KEYS[apiError.message as keyof typeof CONFLICT_KEYS]
        return key ? t(key) : undefined
      },
      500: t("errors.server"),
    },
  })
}
