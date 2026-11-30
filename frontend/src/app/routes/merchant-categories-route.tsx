import { useQueryClient } from "@tanstack/react-query"
import { invalidateMerchantDashboard } from "@/features/merchant-dashboard"
import { MerchantCategoriesPage } from "@/features/merchant-products"

export function MerchantCategoriesRoute() {
  const queryClient = useQueryClient()
  return (
    <MerchantCategoriesPage
      onCatalogChanged={() => invalidateMerchantDashboard(queryClient)}
    />
  )
}
