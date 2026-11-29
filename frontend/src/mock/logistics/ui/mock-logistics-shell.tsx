import type { ReactNode } from "react"
import { useTranslation } from "react-i18next"
import { MockShell } from "@/shared/ui/mock-shell"
import { mockLogisticsAuth } from "../model/auth"
import { MOCK_LOGISTICS_ROUTE_PATHS } from "../model/paths"

const { useMockAuth } = mockLogisticsAuth

export function MockLogisticsShell({ children }: { children: ReactNode }) {
  const { t } = useTranslation("mocklogistics")
  const { session, signOut } = useMockAuth()

  return (
    <MockShell
      homePath={MOCK_LOGISTICS_ROUTE_PATHS.list}
      title={t("shell.title")}
      subtitle={t("shell.subtitle")}
      sandbox={t("shell.sandbox")}
      footer={t("shell.footer")}
      signedIn={Boolean(session)}
      signOut={() => void signOut()}
      signOutLabel={t("auth.signOut")}
    >
      {children}
    </MockShell>
  )
}
