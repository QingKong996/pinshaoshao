import { useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query"
import { ApiError } from "@/shared/api/client"
import {
  cancelOrderForPayment,
  closeOrderPayment,
  createOrderPayment,
  payOrderPayment,
} from "../api/payments"
import type { OrderPayment } from "../types"
import { CheckoutUnavailableError, PaymentClosedError } from "./errors"
import { paymentQueryKeys } from "./queries"

export type StartPaymentOutcome =
  | { kind: "settled"; payment: OrderPayment }
  | { kind: "redirect"; payment: OrderPayment; checkoutURL: string }

export type ClosePaymentOutcome =
  | { kind: "settled"; payment: OrderPayment }
  | { kind: "closed"; payment: OrderPayment }
  | { kind: "cancelled" }

function invalidateOrderPayment(queryClient: QueryClient, orderID: number) {
  void queryClient.invalidateQueries({
    queryKey: paymentQueryKeys.orderPayment(orderID),
  })
}

export function useStartPayment() {
  const queryClient = useQueryClient()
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
    onSettled: (_outcome, _error, orderID) =>
      invalidateOrderPayment(queryClient, orderID),
  })
}

export function useClosePayment() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (orderID: number): Promise<ClosePaymentOutcome> => {
      let payment: OrderPayment
      try {
        payment = await createOrderPayment(orderID)
      } catch (error) {
        if (error instanceof ApiError && error.status === 409) {
          await cancelOrderForPayment(orderID)
          return { kind: "cancelled" }
        }
        throw error
      }
      const finalPayment =
        payment.status === "pending"
          ? await closeOrderPayment(payment.payment_no)
          : payment

      return finalPayment.status === "succeeded"
        ? { kind: "settled", payment: finalPayment }
        : { kind: "closed", payment: finalPayment }
    },
    onSettled: (_outcome, _error, orderID) =>
      invalidateOrderPayment(queryClient, orderID),
  })
}
