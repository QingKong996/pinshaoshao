import { useTranslation } from "react-i18next"
import { subOrderStatusBadgeVariant } from "@/shared/model/order-status"
import { Badge } from "@/shared/ui/badge"
import type { MerchantOrderStatus } from "../types"

export function MerchantOrderStatusBadge({
  status,
}: {
  status: MerchantOrderStatus
}) {
  const { t } = useTranslation("console")
  return (
    <Badge variant={subOrderStatusBadgeVariant(status)}>
      {t(`orders.status.${status}`)}
    </Badge>
  )
}
