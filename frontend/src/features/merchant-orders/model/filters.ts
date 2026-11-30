import {
  ALL_STATUS_FILTER,
  buildStatusListQuery,
  type StatusFilterValue,
} from "@/shared/model/list-filters"
import type {
  MerchantOrderListQuery,
  MerchantOrderStatus,
} from "../types"

export const ALL = ALL_STATUS_FILTER
export type StatusFilter = StatusFilterValue<MerchantOrderStatus>

export const MERCHANT_ORDER_STATUSES: MerchantOrderStatus[] = [
  "pending_payment",
  "awaiting_shipment",
  "shipped",
  "completed",
  "cancelled",
]

export function buildMerchantOrderListQuery(params: {
  page: number
  pageSize: number
  statusFilter: StatusFilter
}): MerchantOrderListQuery {
  return buildStatusListQuery(params)
}
