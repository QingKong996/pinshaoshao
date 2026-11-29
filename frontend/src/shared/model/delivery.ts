import { z } from "zod"

export const DELIVERY_LIMITS = {
  receiverName: 50,
  receiverPhone: 32,
  shippingAddress: 1000,
} as const

type DeliveryValidationMessages = {
  receiverNameRequired: string
  receiverNameLength: string
  receiverPhoneRequired: string
  receiverPhoneLength: string
  shippingAddressRequired: string
  shippingAddressLength: string
}

export function createDeliverySchema(messages: DeliveryValidationMessages) {
  return z.object({
    receiver_name: z
      .string()
      .trim()
      .min(1, messages.receiverNameRequired)
      .max(DELIVERY_LIMITS.receiverName, messages.receiverNameLength),
    receiver_phone: z
      .string()
      .trim()
      .min(1, messages.receiverPhoneRequired)
      .max(DELIVERY_LIMITS.receiverPhone, messages.receiverPhoneLength),
    shipping_address: z
      .string()
      .trim()
      .min(1, messages.shippingAddressRequired)
      .max(DELIVERY_LIMITS.shippingAddress, messages.shippingAddressLength),
  })
}
