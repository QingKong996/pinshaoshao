import { useTranslation } from "react-i18next"
import { Badge } from "@/shared/ui/badge"
import type { ProductStatus } from "../types"

export function ProductStatusBadge({ status }: { status: ProductStatus }) {
  const { t } = useTranslation("console")
  const isOnShelf = status === "on_shelf"

  return (
    <Badge variant={isOnShelf ? "success" : "destructive"}>
      {t(`productStatus.${status}`)}
    </Badge>
  )
}
