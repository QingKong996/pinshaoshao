import { useQueryClient } from "@tanstack/react-query"
import { useParams } from "react-router"
import { useAuth } from "@/features/auth"
import { feedQueryKeys } from "@/features/feed"
import { OrderShipmentPanel } from "@/features/logistics"
import {
  OrderDetailPage,
  OrderSignedOut,
  orderQueryKeys,
} from "@/features/order"
import { OrderPaymentPanel, OrderRefundPanel } from "@/features/payment"

export function OrderDetailRoute() {
  const { session } = useAuth()
  const { orderID } = useParams()
  const queryClient = useQueryClient()

  if (!session) {
    return <OrderSignedOut />
  }

  function invalidateOrder(id: number) {
    void queryClient.invalidateQueries({
      queryKey: orderQueryKeys.order(id),
    })
    void queryClient.invalidateQueries({
      queryKey: orderQueryKeys.orders(),
    })
  }

  function invalidateCatalog() {
    void queryClient.invalidateQueries({ queryKey: feedQueryKeys.feed() })
  }

  return (
    <OrderDetailPage
      orderID={Number(orderID)}
      onOrderCancelled={invalidateCatalog}
      renderSidebar={(order) => {
        if (order.status === "cancelled") {
          return <OrderRefundPanel orderID={order.id} />
        }
        if (order.status !== "pending_payment" && order.status !== "paid") {
          return null
        }
        return (
          <OrderPaymentPanel
            orderID={order.id}
            orderStatus={order.status}
            amountCents={order.total_amount_cents}
            expiresAt={order.expires_at}
            paidAt={order.paid_at}
            onPaymentSettled={() => invalidateOrder(order.id)}
            onOrderCancelled={() => {
              invalidateOrder(order.id)
              invalidateCatalog()
            }}
          />
        )
      }}
      renderSubOrderFooter={(order, subOrder) => {
        if (
          subOrder.status !== "awaiting_shipment" &&
          subOrder.status !== "shipped" &&
          subOrder.status !== "completed"
        ) {
          return null
        }
        return (
          <OrderShipmentPanel
            orderID={order.id}
            subOrderID={subOrder.id}
            subOrderStatus={subOrder.status}
          />
        )
      }}
    />
  )
}
