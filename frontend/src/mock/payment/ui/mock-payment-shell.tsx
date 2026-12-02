import { MockShell } from "@/mock/shared/mock-shell"
import { mockPaymentAuth } from "../model/auth"
import { MOCK_PAYMENT_ROUTE_PATHS } from "../model/paths"

function MockPaymentShellLayout() {
  const { session, signOut } = mockPaymentAuth.useMockAuth()

  return (
    <MockShell
      namespace="mockpayment"
      homePath={MOCK_PAYMENT_ROUTE_PATHS.list}
      signedIn={Boolean(session)}
      signOut={() => void signOut()}
    />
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
