import type { ParseKeys, TFunction } from "i18next"
import { z } from "zod"
import type { ProductSKU, ProductSKUInput } from "../types"

export const MAX_SPECS = 5
const MAX_SPEC_KEY_LENGTH = 20
const MAX_SPEC_VALUE_LENGTH = 50
const PRICE_PATTERN = /^\d+(\.\d{1,2})?$/

const VALIDATION_MESSAGES = {
  specKeyRequired: "skuForm.errors.specKeyRequired",
  specValueRequired: "skuForm.errors.specValueRequired",
  specDuplicate: "skuForm.errors.specDuplicate",
  specKeyTooLong: "skuForm.errors.specKeyTooLong",
  specValueTooLong: "skuForm.errors.specValueTooLong",
  specsTaken: "errors.productSKUAlreadyExists",
  specLimit: "skuForm.errors.specLimit",
  priceRequired: "skuForm.errors.priceRequired",
  priceInvalid: "skuForm.errors.priceInvalid",
  priceTooLarge: "skuForm.errors.priceTooLarge",
} as const

const skuFormSchema = z.object({
  specs: z.array(z.object({ key: z.string(), value: z.string() })),
  price: z.string(),
  is_enabled: z.boolean(),
})

export type FormValues = z.infer<typeof skuFormSchema>

export function buildFormSchema(specsEditable: boolean, skus: readonly ProductSKU[] = [], currentSKUID?: number) {
  return skuFormSchema.superRefine((values, context) => {
    const seenKeys = new Set<string>()
    values.specs.forEach((spec, index) => {
      const key = spec.key.trim()
      if (specsEditable) {
        if (!key) {
          context.addIssue({
            code: "custom",
            message: VALIDATION_MESSAGES.specKeyRequired,
            path: ["specs", index, "key"],
          })
        } else if (seenKeys.has(key)) {
          context.addIssue({
            code: "custom",
            message: VALIDATION_MESSAGES.specDuplicate,
            path: ["specs", index, "key"],
          })
        } else if ([...key].length > MAX_SPEC_KEY_LENGTH) {
          context.addIssue({
            code: "custom",
            message: VALIDATION_MESSAGES.specKeyTooLong,
            path: ["specs", index, "key"],
          })
        }
        if (key) {
          seenKeys.add(key)
        }
      }
      const value = spec.value.trim()
      if (!value) {
        context.addIssue({
          code: "custom",
          message: VALIDATION_MESSAGES.specValueRequired,
          path: ["specs", index, "value"],
        })
      } else if ([...value].length > MAX_SPEC_VALUE_LENGTH) {
        context.addIssue({
          code: "custom",
          message: VALIDATION_MESSAGES.specValueTooLong,
          path: ["specs", index, "value"],
        })
      }
    })
    if (specsEditable && values.specs.length > MAX_SPECS) {
      context.addIssue({
        code: "custom",
        message: VALIDATION_MESSAGES.specLimit,
        path: ["specs", MAX_SPECS],
      })
    }
    if (skus.some((sku) => sku.id !== currentSKUID &&
      Object.keys(sku.specs).length === values.specs.length &&
      values.specs.every(({ key, value }) =>
        Object.hasOwn(sku.specs, key.trim()) && sku.specs[key.trim()] === value.trim(),
      )
    )) {
      context.addIssue({ code: "custom", message: VALIDATION_MESSAGES.specsTaken, path: ["specs", "root"] })
    }
    const price = values.price.trim()
    if (!price) {
      context.addIssue({
        code: "custom",
        message: VALIDATION_MESSAGES.priceRequired,
        path: ["price"],
      })
    } else if (!PRICE_PATTERN.test(price)) {
      context.addIssue({
        code: "custom",
        message: VALIDATION_MESSAGES.priceInvalid,
        path: ["price"],
      })
    } else if (!Number.isSafeInteger(priceInCents(price))) {
      context.addIssue({ code: "custom", message: VALIDATION_MESSAGES.priceTooLarge, path: ["price"] })
    }
  })
}

export function translateValidationMessage(
  message: string | undefined,
  translate: TFunction<"console">,
) {
  if (!message) {
    return undefined
  }
  return message === VALIDATION_MESSAGES.specLimit
    ? translate(message as ParseKeys<"console">, { max: MAX_SPECS })
    : translate(message as ParseKeys<"console">)
}

export function fixedSpecKeys(sku: ProductSKU | undefined, skus: ProductSKU[]) {
  const source = sku && skus.length > 1 ? [sku] : skus
  const keys = new Set<string>()
  for (const item of source) {
    for (const key of Object.keys(item.specs)) {
      keys.add(key)
    }
  }
  return [...keys].sort((left, right) => left.localeCompare(right))
}

export function initialSpecs(
  sku: ProductSKU | undefined,
  specsEditable: boolean,
  keys: string[],
) {
  if (specsEditable) {
    return sku
      ? Object.entries(sku.specs)
        .sort(([left], [right]) => left.localeCompare(right))
        .map(([key, value]) => ({ key, value }))
      : [{ key: "", value: "" }]
  }
  return keys.map((key) => ({ key, value: sku?.specs[key] ?? "" }))
}

export function skuToInput(values: FormValues): ProductSKUInput {
  return {
    specs: Object.fromEntries(
      values.specs.map((spec) => [spec.key.trim(), spec.value.trim()]),
    ),
    price_cents: priceInCents(values.price.trim()),
    is_enabled: values.is_enabled,
  }
}

function priceInCents(price: string) {
  const [units, fraction = ""] = price.split(".")
  return Number(`${units}${fraction.padEnd(2, "0")}`)
}

export function skuPriceInputValue(priceCents: number) {
  const digits = String(priceCents).padStart(3, "0")
  const fraction = digits.slice(-2).replace(/0+$/, "")
  return fraction ? `${digits.slice(0, -2)}.${fraction}` : digits.slice(0, -2)
}
