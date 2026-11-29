import type { ReactNode } from "react"
import { useTranslation } from "react-i18next"
import { MockShell } from "@/shared/ui/mock-shell"
import { mockPaymentAuth } from "../model/auth"
import { MOCK_PAYMENT_ROUTE_PATHS } from "../model/paths"

const { useMockAuth } = mockPaymentAuth

export function MockPaymentShell({ children }: { children: ReactNode }) {
  const { t } = useTranslation("mockpayment")
  const { session, signOut } = useMockAuth()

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
      {children}
    </MockShell>
  )
}
