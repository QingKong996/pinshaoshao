import { buyerApiClient, merchantApiClient } from "@/shared/api/client"
import type {
  CreateShipmentInput,
  OrderShipmentListResult,
  Shipment,
  ShipmentListQuery,
  ShipmentListResult,
} from "../types"

const SHIPMENTS_PATH = "/shipments"
const MERCHANT_SHIPMENTS_PATH = "/merchant/shipments"

function shipmentPath(basePath: string, shipmentNo: string) {
  return `${basePath}/${encodeURIComponent(shipmentNo)}`
}

export async function listOrderShipments(orderID: number) {
  const { data } = await buyerApiClient.get<OrderShipmentListResult>(
    SHIPMENTS_PATH,
    { params: { order_id: orderID } },
  )
  return data
}

export async function getBuyerShipment(shipmentNo: string) {
  const { data } = await buyerApiClient.get<Shipment>(
    shipmentPath(SHIPMENTS_PATH, shipmentNo),
  )
  return data
}

export async function createShipment(input: CreateShipmentInput) {
  const { data } = await merchantApiClient.post<Shipment>(
    MERCHANT_SHIPMENTS_PATH,
    input,
  )
  return data
}

export async function listMerchantShipments(query: ShipmentListQuery) {
  const { data } = await merchantApiClient.get<ShipmentListResult>(
    MERCHANT_SHIPMENTS_PATH,
    { params: query },
  )
  return data
}

export async function getMerchantShipment(shipmentNo: string) {
  const { data } = await merchantApiClient.get<Shipment>(
    shipmentPath(MERCHANT_SHIPMENTS_PATH, shipmentNo),
  )
  return data
}
