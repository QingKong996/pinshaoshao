import { Truck } from "lucide-react"
import { useTranslation } from "react-i18next"
import { SignedOutState } from "@/shared/ui/signed-out-state"

export function ShipmentSignedOut() {
  const { t } = useTranslation("logistics")

  return (
    <SignedOutState
      icon={Truck}
      documentTitle={t("signedOut.documentTitle")}
      title={t("signedOut.title")}
      description={t("signedOut.description")}
      actionLabel={t("signedOut.action")}
    />
  )
}
