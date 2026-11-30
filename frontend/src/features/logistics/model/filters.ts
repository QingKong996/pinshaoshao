import {
  ALL_STATUS_FILTER,
  buildStatusListQuery,
  type StatusFilterValue,
} from "@/shared/model/list-filters"
import type { ShipmentListQuery, ShipmentStatus } from "../types"

export const ALL = ALL_STATUS_FILTER
export type ShipmentStatusFilter = StatusFilterValue<ShipmentStatus>

export const SHIPMENT_STATUSES: ShipmentStatus[] = [
  "pending_pickup",
  "picked_up",
  "in_transit",
  "at_transit_hub",
  "out_for_delivery",
  "delivered",
]

export function buildShipmentListQuery(params: {
  page: number
  pageSize: number
  statusFilter: ShipmentStatusFilter
}): ShipmentListQuery {
  return buildStatusListQuery(params)
}
