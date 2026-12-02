import { MockSignInPage } from "@/mock/shared/mock-sign-in-page"
import { mockLogisticsAuth } from "../model/auth"
import { MOCK_LOGISTICS_ROUTE_PATHS } from "../model/paths"

export function MockLogisticsSignInPage() {
  const { session, signIn } = mockLogisticsAuth.useMockAuth()

  return (
    <MockSignInPage
      namespace="mocklogistics"
      signedIn={Boolean(session)}
      fallbackPath={MOCK_LOGISTICS_ROUTE_PATHS.list}
      signIn={signIn}
    />
  )
}
