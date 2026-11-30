import { merchantApiClient } from "@/shared/api/client"
import type { InventoryItem } from "../types"

export async function listInventory() {
  const { data } = await merchantApiClient.get<InventoryItem[]>(
    "/merchant/inventory",
  )
  return data
}

export async function updateInventoryTotalStock(
  skuID: number,
  totalStock: number,
  version: number,
) {
  const { data } = await merchantApiClient.patch<InventoryItem>(
    `/merchant/inventory/${skuID}`,
    { total_stock: totalStock, version },
  )
  return data
}
