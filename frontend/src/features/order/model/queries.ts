import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { getOrder, listOrders } from "../api/orders"

const PENDING_PAYMENT_POLL_INTERVAL_MS = 3_000

export const orderQueryKeys = {
  orders: () => ["orders"] as const,
  orderList: (page: number, pageSize: number) =>
    ["orders", page, pageSize] as const,
  order: (orderID: number) => ["order", orderID] as const,
}

export function useOrders(page: number, pageSize: number) {
  return useQuery({
    queryKey: orderQueryKeys.orderList(page, pageSize),
    queryFn: () => listOrders(page, pageSize),
    placeholderData: keepPreviousData,
  })
}

export function useOrder(orderID: number) {
  return useQuery({
    queryKey: orderQueryKeys.order(orderID),
    queryFn: () => getOrder(orderID),
    enabled: Number.isInteger(orderID) && orderID > 0,
    refetchInterval: (query) =>
      query.state.data?.status === "pending_payment"
        ? PENDING_PAYMENT_POLL_INTERVAL_MS
        : false,
  })
}
