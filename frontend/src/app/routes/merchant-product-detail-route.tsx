import { useQueryClient } from "@tanstack/react-query"
import { useParams } from "react-router"
import { invalidateMerchantDashboard } from "@/features/merchant-dashboard"
import { MerchantProductDetailPage } from "@/features/merchant-products"
import { MERCHANT_CONSOLE_PATHS } from "../merchant-navigation"

export function MerchantProductDetailRoute() {
  const { productID } = useParams()
  const queryClient = useQueryClient()
  return (
    <MerchantProductDetailPage
      productID={Number(productID)}
      backHref={MERCHANT_CONSOLE_PATHS.products}
      onCatalogChanged={() => invalidateMerchantDashboard(queryClient)}
    />
  )
}
