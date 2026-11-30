import { useQueryClient } from "@tanstack/react-query"
import { invalidateMerchantDashboard } from "@/features/merchant-dashboard"
import { MerchantInventoryPage } from "@/features/merchant-products"
import { merchantConsoleProductPath } from "../merchant-navigation"

export function MerchantInventoryRoute() {
  const queryClient = useQueryClient()
  return (
    <MerchantInventoryPage
      productHref={merchantConsoleProductPath}
      onCatalogChanged={() => invalidateMerchantDashboard(queryClient)}
    />
  )
}
