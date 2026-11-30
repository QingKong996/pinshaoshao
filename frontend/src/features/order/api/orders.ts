import { buyerApiClient } from "@/shared/api/client"
import type {
  CreateDirectOrderInput,
  CreateOrderInput,
  Order,
  OrderListResponse,
} from "../types"

export async function createOrder(input: CreateOrderInput) {
  const { data } = await buyerApiClient.post<Order>("/orders", input)
  return data
}

export async function createDirectOrder(input: CreateDirectOrderInput) {
  const { data } = await buyerApiClient.post<Order>("/orders/direct", input)
  return data
}

export async function listOrders(page: number, pageSize: number) {
  const { data } = await buyerApiClient.get<OrderListResponse>("/orders", {
    params: { page, page_size: pageSize },
  })
  return data
}

export async function getOrder(orderID: number) {
  const { data } = await buyerApiClient.get<Order>(`/orders/${orderID}`)
  return data
}

export async function cancelOrder(orderID: number) {
  const { data } = await buyerApiClient.post<Order>(
    `/orders/${orderID}/cancel`,
  )
  return data
}
