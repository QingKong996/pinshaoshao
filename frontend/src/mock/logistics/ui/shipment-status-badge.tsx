import { useTranslation } from "react-i18next"
import { Badge } from "@/shared/ui/badge"
import type { ShipmentStatus } from "../dto/shipment"

const SHIPMENT_STATUS_VARIANT: Record<
  ShipmentStatus,
  "warning" | "brand" | "info" | "success"
> = {
  pending_outbound: "warning",
  pending_pickup: "brand",
  picked_up: "info",
  in_transit: "info",
  at_transit_hub: "info",
  out_for_delivery: "brand",
  delivered: "success",
}

export function ShipmentStatusBadge({ status }: { status: ShipmentStatus }) {
  const { t } = useTranslation("mocklogistics")
  return (
    <Badge variant={SHIPMENT_STATUS_VARIANT[status]}>
      {t(`status.${status}`)}
    </Badge>
  )
}
