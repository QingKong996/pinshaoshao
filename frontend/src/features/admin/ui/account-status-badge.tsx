import { useTranslation } from "react-i18next"
import { Badge } from "@/shared/ui/badge"
import type { AccountStatus } from "../types"

export function AccountStatusBadge({ status }: { status: AccountStatus }) {
  const { t } = useTranslation("admin")
  const isActive = status === "active"

  return (
    <Badge variant={isActive ? "secondary" : "destructive"}>
      {isActive ? t("status.active") : t("status.banned")}
    </Badge>
  )
}
