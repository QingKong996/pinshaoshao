import { useTranslation } from "react-i18next"
import { Navigate } from "react-router"
import { MockSignInForm } from "@/mock/auth/sign-in-form"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/shared/ui/card"

export function MockSignInPage({
  namespace,
  signedIn,
  fallbackPath,
  signIn,
}: {
  namespace: "mockpayment" | "mocklogistics"
  signedIn: boolean
  fallbackPath: string
  signIn: (username: string, password: string) => Promise<void>
}) {
  const { t } = useTranslation(namespace)
  useDocumentTitle(t("documentTitle.signIn"))

  if (signedIn) {
    return <Navigate to={fallbackPath} replace />
  }

  return (
    <div className="mx-auto w-full max-w-md">
      <Card>
        <CardHeader>
          <CardTitle>{t("auth.title")}</CardTitle>
          <CardDescription>{t("auth.description")}</CardDescription>
        </CardHeader>
        <CardContent>
          <MockSignInForm
            fallbackPath={fallbackPath}
            signIn={signIn}
            labels={{
              username: t("auth.username"),
              password: t("auth.password"),
              submit: t("auth.submit"),
              submitting: t("auth.submitting"),
              invalidCredentials: t("auth.invalidCredentials"),
              unavailable: t("auth.unavailable"),
            }}
          />
        </CardContent>
      </Card>
    </div>
  )
}
