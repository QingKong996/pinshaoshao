import { MockSignInPage } from "@/mock/shared/mock-sign-in-page"
import { mockPaymentAuth } from "../model/auth"
import { MOCK_PAYMENT_ROUTE_PATHS } from "../model/paths"

export function MockPaymentSignInPage() {
  const { session, signIn } = mockPaymentAuth.useMockAuth()

  return (
    <MockSignInPage
      namespace="mockpayment"
      signedIn={Boolean(session)}
      fallbackPath={MOCK_PAYMENT_ROUTE_PATHS.list}
      signIn={signIn}
    />
  )
}
