import type { ReactNode } from "react"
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
  signedIn,
  fallbackPath,
  documentTitle,
  title,
  description,
  signIn,
  labels,
  renderShell,
}: {
  signedIn: boolean
  fallbackPath: string
  documentTitle: string
  title: string
  description: string
  signIn: (username: string, password: string) => Promise<void>
  labels: {
    username: string
    password: string
    submit: string
    submitting: string
    invalidCredentials: string
    unavailable: string
  }
  renderShell: (children: ReactNode) => ReactNode
}) {
  useDocumentTitle(documentTitle)

  if (signedIn) {
    return <Navigate to={fallbackPath} replace />
  }

  return renderShell(
    <div className="mx-auto w-full max-w-md">
      <Card>
        <CardHeader>
          <CardTitle>{title}</CardTitle>
          <CardDescription>{description}</CardDescription>
        </CardHeader>
        <CardContent>
          <MockSignInForm
            fallbackPath={fallbackPath}
            signIn={signIn}
            labels={labels}
          />
        </CardContent>
      </Card>
    </div>,
  )
}
