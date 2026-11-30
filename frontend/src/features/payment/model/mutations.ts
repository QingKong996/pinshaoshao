import { useMutation } from "@tanstack/react-query"
import {
  closeOrderPayment,
  createOrderPayment,
  payOrderPayment,
} from "../api/payments"
import type { OrderPayment } from "../types"
import { CheckoutUnavailableError, PaymentClosedError } from "./errors"

export type StartPaymentOutcome =
  | { kind: "settled"; payment: OrderPayment }
  | { kind: "redirect"; payment: OrderPayment; checkoutURL: string }

export type ClosePaymentOutcome =
  | { kind: "settled"; payment: OrderPayment }
  | { kind: "closed"; payment: OrderPayment }

export function useStartPayment() {
  return useMutation({
    mutationFn: async (orderID: number): Promise<StartPaymentOutcome> => {
      const payment = await createOrderPayment(orderID)
      const session =
        payment.status === "pending"
          ? await payOrderPayment(payment.payment_no)
          : payment

      if (session.status === "succeeded") {
        return { kind: "settled", payment: session }
      }
      if (session.status === "closed") {
        throw new PaymentClosedError()
      }

      const checkoutURL = session.checkout_url?.trim() ?? ""
      if (!checkoutURL) {
        throw new CheckoutUnavailableError()
      }
      return { kind: "redirect", payment: session, checkoutURL }
    },
  })
}

export function useClosePayment() {
  return useMutation({
    mutationFn: async (orderID: number): Promise<ClosePaymentOutcome> => {
      const payment = await createOrderPayment(orderID)
      const finalPayment =
        payment.status === "pending"
          ? await closeOrderPayment(payment.payment_no)
          : payment

      return finalPayment.status === "succeeded"
        ? { kind: "settled", payment: finalPayment }
        : { kind: "closed", payment: finalPayment }
    },
  })
}
