import { merchantApiClient } from "@/shared/api/client"
import type { Dashboard } from "../types"

export async function getDashboard() {
  const { data } = await merchantApiClient.get<Dashboard>("/merchant/dashboard")
  return data
}
