import type { ParseKeys, TFunction } from "i18next"
import { z } from "zod"
import { createDeliverySchema } from "@/shared/model/delivery"

const VALIDATION_MESSAGES = {
  receiverNameRequired: "checkout.errors.receiverNameRequired",
  receiverNameLength: "checkout.errors.receiverNameLength",
  receiverPhoneRequired: "checkout.errors.receiverPhoneRequired",
  receiverPhoneLength: "checkout.errors.receiverPhoneLength",
  shippingAddressRequired: "checkout.errors.shippingAddressRequired",
  shippingAddressLength: "checkout.errors.shippingAddressLength",
} as const

export const checkoutFormSchema = createDeliverySchema(VALIDATION_MESSAGES)

export type CheckoutFormValues = z.infer<typeof checkoutFormSchema>

export const INITIAL_CHECKOUT_VALUES: CheckoutFormValues = {
  receiver_name: "",
  receiver_phone: "",
  shipping_address: "",
}

export function translateCheckoutValidationMessage(
  message: string | undefined,
  t: TFunction<"order">,
) {
  if (!message) {
    return undefined
  }
  return t(message as ParseKeys<"order">)
}
