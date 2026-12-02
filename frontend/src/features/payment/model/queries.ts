import { useQuery } from "@tanstack/react-query"
import { ApiError } from "@/shared/api/client"
import { getOrderPayment } from "../api/payments"

const REFUND_POLL_INTERVAL_MS = 5_000

export const paymentQueryKeys = {
  orderPayment: (orderID: number) => ["payment", "order", orderID] as const,
}

export function useOrderPayment(
  orderID: number,
  { enabled = true, trackRefund = false } = {},
) {
  return useQuery({
    queryKey: paymentQueryKeys.orderPayment(orderID),
    queryFn: async () => {
      try {
        return await getOrderPayment(orderID)
      } catch (error) {
        if (error instanceof ApiError && error.status === 404) {
          return null
        }
        throw error
      }
    },
    enabled: enabled && Number.isInteger(orderID) && orderID > 0,
    refetchOnMount: trackRefund ? "always" : true,
    refetchInterval: (query) =>
      trackRefund &&
      (query.state.data?.awaiting_provider_result ||
        (query.state.data?.refund?.status === "pending" && !query.state.data.refund.retry_stopped))
        ? REFUND_POLL_INTERVAL_MS
        : false,
  })
}
