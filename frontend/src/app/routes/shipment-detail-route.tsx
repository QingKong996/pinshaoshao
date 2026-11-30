import { useTranslation } from "react-i18next"
import { useParams } from "react-router"
import { useAuth } from "@/features/auth"
import { ShipmentDetailPage, ShipmentSignedOut } from "@/features/logistics"

export function ShipmentDetailRoute() {
  const { t } = useTranslation("logistics")
  const { session } = useAuth()
  const { shipmentNo } = useParams()

  if (!session) {
    return <ShipmentSignedOut />
  }

  return (
    <ShipmentDetailPage
      shipmentNo={shipmentNo ?? ""}
      scope="buyer"
      backTo="/orders"
      backLabel={t("actions.backToOrders")}
    />
  )
}
