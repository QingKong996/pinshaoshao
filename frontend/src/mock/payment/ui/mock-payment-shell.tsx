import { useTranslation } from "react-i18next"
import { Outlet } from "react-router"
import { MockShell } from "@/mock/shared/mock-shell"
import { mockPaymentAuth } from "../model/auth"
import { MOCK_PAYMENT_ROUTE_PATHS } from "../model/paths"

function MockPaymentShellLayout() {
  const { t } = useTranslation("mockpayment")
  const { session, signOut } = mockPaymentAuth.useMockAuth()

  return (
    <MockShell
      homePath={MOCK_PAYMENT_ROUTE_PATHS.list}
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

export function MockPaymentLayout({
  onSessionChange,
}: {
  onSessionChange?: () => void
}) {
  return (
    <mockPaymentAuth.Provider onSessionChange={onSessionChange}>
      <MockPaymentShellLayout />
    </mockPaymentAuth.Provider>
  )
}

export const MockPaymentProtected = mockPaymentAuth.ProtectedOutlet
