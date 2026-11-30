import { useQueryClient } from "@tanstack/react-query"
import { ShipSubOrderButton } from "@/features/logistics"
import {
  MerchantOrdersPage,
  merchantOrderQueryKeys,
} from "@/features/merchant-orders"

export function MerchantOrdersRoute() {
  const queryClient = useQueryClient()

  return (
    <MerchantOrdersPage
      renderRowActions={(order) =>
        order.status === "awaiting_shipment" ? (
          <ShipSubOrderButton
            subOrderID={order.id}
            onCreated={() => {
              void queryClient.invalidateQueries({
                queryKey: merchantOrderQueryKeys.orders(),
              })
            }}
          />
        ) : null
      }
    />
  )
}
