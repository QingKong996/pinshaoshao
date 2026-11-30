import { merchantApiClient } from "@/shared/api/client"
import type { ShopProfile } from "../types"

export async function getShopProfile() {
  const { data } = await merchantApiClient.get<ShopProfile>("/merchant/shop")
  return data
}
