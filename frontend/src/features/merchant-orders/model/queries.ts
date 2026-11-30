import { keepPreviousData, useQuery } from "@tanstack/react-query"
import {
  getMerchantOrder,
  getMerchantOrderReceiver,
  listMerchantOrders,
} from "../api/orders"
import type { MerchantOrderListQuery } from "../types"

export const merchantOrderQueryKeys = {
  orders: () => ["merchant", "orders"] as const,
  orderList: (query: MerchantOrderListQuery) =>
    ["merchant", "orders", query] as const,
  order: (subOrderID: number) => ["merchant", "order", subOrderID] as const,
  receiver: (subOrderID: number) =>
    ["merchant", "order", subOrderID, "receiver"] as const,
}

export function useMerchantOrders(query: MerchantOrderListQuery) {
  return useQuery({
    queryKey: merchantOrderQueryKeys.orderList(query),
    queryFn: () => listMerchantOrders(query),
    placeholderData: keepPreviousData,
  })
}

export function useMerchantOrder(subOrderID: number) {
  return useQuery({
    queryKey: merchantOrderQueryKeys.order(subOrderID),
    queryFn: () => getMerchantOrder(subOrderID),
    enabled: Number.isInteger(subOrderID) && subOrderID > 0,
  })
}

export function useMerchantOrderReceiver(subOrderID: number, enabled = true) {
  return useQuery({
    queryKey: merchantOrderQueryKeys.receiver(subOrderID),
    queryFn: () => getMerchantOrderReceiver(subOrderID),
    enabled: enabled && Number.isInteger(subOrderID) && subOrderID > 0,
  })
}
