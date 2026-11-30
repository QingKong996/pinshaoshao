import { useTranslation } from "react-i18next"
import { MockSignInPage } from "@/mock/shared/mock-sign-in-page"
import { mockLogisticsAuth } from "../model/auth"
import { MOCK_LOGISTICS_ROUTE_PATHS } from "../model/paths"

export function MockLogisticsSignInPage() {
  const { t } = useTranslation("mocklogistics")
  const { session, signIn } = mockLogisticsAuth.useMockAuth()

  return (
    <MockSignInPage
      signedIn={Boolean(session)}
      fallbackPath={MOCK_LOGISTICS_ROUTE_PATHS.list}
      documentTitle={t("documentTitle.signIn")}
      title={t("auth.title")}
      description={t("auth.description")}
      signIn={signIn}
      labels={{
        username: t("auth.username"),
        password: t("auth.password"),
        submit: t("auth.submit"),
        submitting: t("auth.submitting"),
        invalidCredentials: t("auth.invalidCredentials"),
        unavailable: t("auth.unavailable"),
      }}
      renderShell={(children) => children}
    />
  )
}
