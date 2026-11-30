import { keepPreviousData, useQuery } from "@tanstack/react-query"
import {
  getBuyerShipment,
  getMerchantShipment,
  listMerchantShipments,
  listOrderShipments,
} from "../api/shipments"
import type { ShipmentListQuery } from "../types"

const TRACKING_REFRESH_INTERVAL = 30_000

export const shipmentQueryKeys = {
  all: () => ["logistics"] as const,
  orderShipments: (orderID: number) =>
    ["logistics", "order", orderID] as const,
  buyerShipment: (shipmentNo: string) =>
    ["logistics", "buyer", shipmentNo] as const,
  merchantShipmentList: (query: ShipmentListQuery) =>
    ["logistics", "merchant", "list", query] as const,
  merchantShipment: (shipmentNo: string) =>
    ["logistics", "merchant", "detail", shipmentNo] as const,
}

export function useOrderShipments(orderID: number, enabled = true) {
  return useQuery({
    queryKey: shipmentQueryKeys.orderShipments(orderID),
    queryFn: () => listOrderShipments(orderID),
    enabled: enabled && Number.isInteger(orderID) && orderID > 0,
    refetchInterval: TRACKING_REFRESH_INTERVAL,
  })
}

export function useBuyerShipment(shipmentNo: string, enabled = true) {
  return useQuery({
    queryKey: shipmentQueryKeys.buyerShipment(shipmentNo),
    queryFn: () => getBuyerShipment(shipmentNo),
    enabled: enabled && shipmentNo !== "",
    refetchInterval: TRACKING_REFRESH_INTERVAL,
  })
}

export function useMerchantShipments(query: ShipmentListQuery) {
  return useQuery({
    queryKey: shipmentQueryKeys.merchantShipmentList(query),
    queryFn: () => listMerchantShipments(query),
    placeholderData: keepPreviousData,
    refetchInterval: TRACKING_REFRESH_INTERVAL,
  })
}

export function useMerchantShipment(shipmentNo: string, enabled = true) {
  return useQuery({
    queryKey: shipmentQueryKeys.merchantShipment(shipmentNo),
    queryFn: () => getMerchantShipment(shipmentNo),
    enabled: enabled && shipmentNo !== "",
    refetchInterval: TRACKING_REFRESH_INTERVAL,
  })
}
