import { buyerApiClient } from "@/shared/api/client"
import type { OrderPayment } from "../types"

const PAYMENTS_PATH = "/payments"

function paymentPath(paymentNo: string) {
  return `${PAYMENTS_PATH}/${encodeURIComponent(paymentNo)}`
}

export async function createOrderPayment(orderID: number) {
  const { data } = await buyerApiClient.post<OrderPayment>(PAYMENTS_PATH, {
    order_id: orderID,
  })
  return data
}

export async function getOrderPayment(orderID: number) {
  const { data } = await buyerApiClient.get<OrderPayment>(
    `/orders/${orderID}/payment`,
  )
  return data
}

export async function payOrderPayment(paymentNo: string) {
  const { data } = await buyerApiClient.post<OrderPayment>(
    `${paymentPath(paymentNo)}/pay`,
  )
  return data
}

export async function closeOrderPayment(paymentNo: string) {
  const { data } = await buyerApiClient.post<OrderPayment>(
    `${paymentPath(paymentNo)}/close`,
  )
  return data
}

export async function cancelOrderForPayment(orderID: number) {
  await buyerApiClient.post(`/orders/${orderID}/cancel`)
}
