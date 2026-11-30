import { useTranslation } from "react-i18next"
import { useParams } from "react-router"
import { ShipmentDetailPage } from "@/features/logistics"
import { MERCHANT_CONSOLE_PATHS } from "../merchant-navigation"

export function MerchantShipmentDetailRoute() {
  const { t } = useTranslation("logistics")
  const { shipmentNo } = useParams()

  return (
    <ShipmentDetailPage
      shipmentNo={shipmentNo ?? ""}
      scope="merchant"
      backTo={MERCHANT_CONSOLE_PATHS.logistics}
      backLabel={t("actions.backToShipments")}
    />
  )
}
