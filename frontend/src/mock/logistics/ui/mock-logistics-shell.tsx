import { useTranslation } from "react-i18next"
import { Outlet } from "react-router"
import { MockShell } from "@/mock/shared/mock-shell"
import { mockLogisticsAuth } from "../model/auth"
import { MOCK_LOGISTICS_ROUTE_PATHS } from "../model/paths"

function MockLogisticsShellLayout() {
  const { t } = useTranslation("mocklogistics")
  const { session, signOut } = mockLogisticsAuth.useMockAuth()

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
      <Outlet />
    </MockShell>
  )
}

export function MockLogisticsLayout({
  onSessionChange,
}: {
  onSessionChange?: () => void
}) {
  return (
    <mockLogisticsAuth.Provider onSessionChange={onSessionChange}>
      <MockLogisticsShellLayout />
    </mockLogisticsAuth.Provider>
  )
}

export const MockLogisticsProtected = mockLogisticsAuth.ProtectedOutlet
