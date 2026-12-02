import { MockShell } from "@/mock/shared/mock-shell"
import { mockLogisticsAuth } from "../model/auth"
import { MOCK_LOGISTICS_ROUTE_PATHS } from "../model/paths"

function MockLogisticsShellLayout() {
  const { session, signOut } = mockLogisticsAuth.useMockAuth()

  return (
    <MockShell
      namespace="mocklogistics"
      homePath={MOCK_LOGISTICS_ROUTE_PATHS.list}
      signedIn={Boolean(session)}
      signOut={() => void signOut()}
    />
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
