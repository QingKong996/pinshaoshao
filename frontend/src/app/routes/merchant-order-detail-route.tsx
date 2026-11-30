import { useQueryClient } from "@tanstack/react-query"
import { useParams } from "react-router"
import { ShipSubOrderButton } from "@/features/logistics"
import {
  MerchantOrderDetailPage,
  merchantOrderQueryKeys,
} from "@/features/merchant-orders"
import { MERCHANT_CONSOLE_PATHS } from "../merchant-navigation"

export function MerchantOrderDetailRoute() {
  const { subOrderID } = useParams()
  const queryClient = useQueryClient()

  return (
    <MerchantOrderDetailPage
      subOrderID={Number(subOrderID)}
      backHref={MERCHANT_CONSOLE_PATHS.orders}
      renderActions={(order) =>
        order.status === "awaiting_shipment" ? (
          <ShipSubOrderButton
            subOrderID={order.id}
            onCreated={() => {
              void queryClient.invalidateQueries({
                queryKey: merchantOrderQueryKeys.orders(),
              })
              void queryClient.invalidateQueries({
                queryKey: merchantOrderQueryKeys.order(order.id),
              })
            }}
          />
        ) : null
      }
    />
  )
}
