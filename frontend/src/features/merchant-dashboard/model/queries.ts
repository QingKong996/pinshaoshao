import { useQuery, type QueryClient } from "@tanstack/react-query"
import { getDashboard } from "../api/dashboard"
import { getShopProfile } from "../api/shop-profile"

export const dashboardQueryKeys = {
  dashboard: () => ["merchant", "dashboard"] as const,
  shop: () => ["merchant", "shop"] as const,
}

export function useDashboard() {
  return useQuery({
    queryKey: dashboardQueryKeys.dashboard(),
    queryFn: getDashboard,
  })
}

export function useShopProfile() {
  return useQuery({
    queryKey: dashboardQueryKeys.shop(),
    queryFn: getShopProfile,
  })
}

export function invalidateMerchantDashboard(queryClient: QueryClient) {
  return queryClient.invalidateQueries({
    queryKey: dashboardQueryKeys.dashboard(),
  })
}
