import { useQueryClient } from "@tanstack/react-query"
import { invalidateMerchantDashboard } from "@/features/merchant-dashboard"
import { MerchantProductsPage } from "@/features/merchant-products"
import { merchantConsoleProductPath } from "../merchant-navigation"

export function MerchantProductsRoute() {
  const queryClient = useQueryClient()
  return (
    <MerchantProductsPage
      productHref={merchantConsoleProductPath}
      onCatalogChanged={() => invalidateMerchantDashboard(queryClient)}
    />
  )
}
