import { merchantApiClient } from "@/shared/api/client"
import type {
  MerchantOrderDetail,
  MerchantOrderListQuery,
  MerchantOrderListResult,
  MerchantOrderReceiver,
} from "../types"

export async function listMerchantOrders(query: MerchantOrderListQuery) {
  const { data } = await merchantApiClient.get<MerchantOrderListResult>(
    "/merchant/orders",
    { params: query },
  )
  return data
}

export async function getMerchantOrder(subOrderID: number) {
  const { data } = await merchantApiClient.get<MerchantOrderDetail>(
    `/merchant/orders/${subOrderID}`,
  )
  return data
}

export async function getMerchantOrderReceiver(subOrderID: number) {
  const { data } = await merchantApiClient.get<MerchantOrderReceiver>(
    `/merchant/orders/${subOrderID}/receiver`,
  )
  return data
}
