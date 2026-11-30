import { useState } from "react"
import { Plus, Truck } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/shared/ui/button"
import type { Shipment } from "../types"
import { ShipmentDispatchDialog } from "./shipment-dispatch-dialog"

export function ShipmentDispatchButton({
  subOrderID,
  onCreated,
}: {
  subOrderID?: number
  onCreated?: (shipment: Shipment) => void
}) {
  const { t } = useTranslation("logistics")
  const [open, setOpen] = useState(false)
  const isSubOrder = subOrderID !== undefined

  return (
    <>
      <Button
        variant={isSubOrder ? "outline" : "default"}
        size={isSubOrder ? "sm" : "default"}
        onClick={() => setOpen(true)}
      >
        {isSubOrder ? <Truck aria-hidden /> : <Plus aria-hidden />}
        {isSubOrder ? t("actions.ship") : t("merchant.newShipment")}
      </Button>
      <ShipmentDispatchDialog
        open={open}
        onOpenChange={setOpen}
        subOrderID={subOrderID}
        onCreated={onCreated}
      />
    </>
  )
}

export function ShipSubOrderButton({
  subOrderID,
  onCreated,
}: {
  subOrderID: number
  onCreated?: (shipment: Shipment) => void
}) {
  return (
    <ShipmentDispatchButton subOrderID={subOrderID} onCreated={onCreated} />
  )
}
