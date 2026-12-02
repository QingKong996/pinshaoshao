import { buyerApiClient } from "@/shared/api/client"
import type { FeedListResponse, ProductDetail } from "../types"

const FEED_PAGE_SIZE = 20

export async function listFeed(page: number, afterProductID?: number) {
  const { data } = await buyerApiClient.get<FeedListResponse>("/feed", {
    params: { page, page_size: FEED_PAGE_SIZE, after_product_id: afterProductID },
  })
  return data
}

export async function getProductDetail(productID: number) {
  const { data } = await buyerApiClient.get<ProductDetail>(
    `/products/${productID}`,
  )
  return data
}
