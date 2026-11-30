import { useTranslation } from "react-i18next"
import {
  subOrderStatusBadgeVariant,
  type StatusBadgeVariant,
} from "@/shared/model/order-status"
import { Badge } from "@/shared/ui/badge"
import type { OrderStatus, SubOrderStatus } from "../types"

function orderVariant(status: OrderStatus): StatusBadgeVariant {
  switch (status) {
    case "pending_payment":
      return "outline"
    case "completed":
      return "secondary"
    case "cancelled":
      return "destructive"
    default:
      return "default"
  }
}

export function OrderStatusBadge({ status }: { status: OrderStatus }) {
  const { t } = useTranslation("order")
  return (
    <Badge variant={orderVariant(status)}>
      {t(`status.${status}`)}
    </Badge>
  )
}

export function SubOrderStatusBadge({ status }: { status: SubOrderStatus }) {
  const { t } = useTranslation("order")
  return (
    <Badge variant={subOrderStatusBadgeVariant(status)}>
      {t(`subStatus.${status}`)}
    </Badge>
  )
}
