import {
  useState,
  type FormEvent,
} from "react"
import { LoaderCircle } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Navigate } from "react-router"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import { Alert, AlertDescription } from "@/shared/ui/alert"
import { Button } from "@/shared/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/shared/ui/card"
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/shared/ui/field"
import { Input } from "@/shared/ui/input"
import { LanguageSwitcher } from "@/shared/ui/language-switcher"
import { PasswordInput } from "@/shared/ui/password-input"
import { BrandMark } from "@/shared/ui/brand-mark"
import { describeAdminLoginError } from "../model/errors"
import { useAdminAuth } from "../model/session-hooks"

const USERNAME_MIN = 5
const USERNAME_MAX = 20
const PASSWORD_MIN = 8
const PASSWORD_MAX = 128

type FieldErrors = {
  username?: string
  password?: string
}

export default function AdminLoginPage() {
  const { t } = useTranslation("admin")
  const { session, signIn } = useAdminAuth()
  useDocumentTitle(t("documentTitle.login"))

  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({})
  const [serverError, setServerError] = useState<unknown>(null)
  const [isSubmitting, setIsSubmitting] = useState(false)

  if (session) {
    return <Navigate to="/admin/users" replace />
  }

  function validate(): FieldErrors {
    const errors: FieldErrors = {}
    const trimmedUsername = username.trim()

    if (!trimmedUsername) {
      errors.username = t("login.validation.usernameRequired")
    } else if (
      trimmedUsername.length < USERNAME_MIN ||
      trimmedUsername.length > USERNAME_MAX
    ) {
      errors.username = t("login.validation.usernameLength", {
        min: USERNAME_MIN,
        max: USERNAME_MAX,
      })
    }

    if (!password) {
      errors.password = t("login.validation.passwordRequired")
    } else if (
      password.length < PASSWORD_MIN ||
      password.length > PASSWORD_MAX
    ) {
      errors.password = t("login.validation.passwordLength", {
        min: PASSWORD_MIN,
        max: PASSWORD_MAX,
      })
    }

    return errors
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const errors = validate()
    setFieldErrors(errors)
    setServerError(null)
    if (Object.keys(errors).length > 0) {
      return
    }

    setIsSubmitting(true)
    try {
      await signIn({ username: username.trim(), password })
    } catch (error) {
      setServerError(error)
    } finally {
      setIsSubmitting(false)
    }
  }

  const usernameErrorId = fieldErrors.username
    ? "admin-login-username-error"
    : undefined
  const passwordErrorId = fieldErrors.password
    ? "admin-login-password-error"
    : undefined

  return (
    <div className="relative grid min-h-svh place-items-center overflow-hidden bg-muted/30 px-5 py-16">
      <div aria-hidden className="pointer-events-none absolute inset-0">
        <div className="absolute inset-0 bg-grid-auth" />
        <div className="absolute -top-32 -left-24 size-96 rounded-full bg-brand/10 blur-3xl" />
      </div>

      <div className="absolute top-5 right-5 z-10">
        <LanguageSwitcher />
      </div>

      <div className="relative w-full max-w-sm">
        <div className="mb-6 flex justify-center">
          <BrandMark />
        </div>

        <Card>
          <CardHeader>
            <CardTitle>{t("login.title")}</CardTitle>
            <CardDescription>{t("login.description")}</CardDescription>
          </CardHeader>
          <CardContent>
            <form
              noValidate
              aria-busy={isSubmitting}
              onSubmit={handleSubmit}
              className="flex flex-col gap-5"
            >
              {serverError ? (
                <Alert variant="destructive">
                  <AlertDescription>
                    {describeAdminLoginError(serverError, t)}
                  </AlertDescription>
                </Alert>
              ) : null}

              <FieldGroup>
                <Field data-invalid={fieldErrors.username ? true : undefined}>
                  <FieldLabel htmlFor="admin-username">
                    {t("login.fields.username")}
                  </FieldLabel>
                  <Input
                    id="admin-username"
                    value={username}
                    onChange={(event) => {
                      setUsername(event.target.value)
                      setFieldErrors((current) => ({
                        ...current,
                        username: undefined,
                      }))
                      setServerError(null)
                    }}
                    autoComplete="username"
                    autoCapitalize="none"
                    spellCheck={false}
                    autoFocus
                    required
                    className="h-10"
                    aria-invalid={fieldErrors.username ? true : undefined}
                    aria-describedby={usernameErrorId}
                  />
                  {fieldErrors.username ? (
                    <FieldError id={usernameErrorId}>
                      {fieldErrors.username}
                    </FieldError>
                  ) : null}
                </Field>

                <Field data-invalid={fieldErrors.password ? true : undefined}>
                  <FieldLabel htmlFor="admin-password">
                    {t("login.fields.password")}
                  </FieldLabel>
                  <PasswordInput
                    id="admin-password"
                    value={password}
                    onChange={(event) => {
                      setPassword(event.target.value)
                      setFieldErrors((current) => ({
                        ...current,
                        password: undefined,
                      }))
                      setServerError(null)
                    }}
                    autoComplete="current-password"
                    required
                    className="h-10"
                    aria-invalid={fieldErrors.password ? true : undefined}
                    aria-describedby={passwordErrorId}
                  />
                  {fieldErrors.password ? (
                    <FieldError id={passwordErrorId}>
                      {fieldErrors.password}
                    </FieldError>
                  ) : null}
                </Field>
              </FieldGroup>

              <Button
                type="submit"
                size="lg"
                disabled={isSubmitting}
                className="h-10 w-full"
              >
                {isSubmitting ? (
                  <>
                    <LoaderCircle className="animate-spin" aria-hidden />
                    {t("login.submitting")}
                  </>
                ) : (
                  t("login.submit")
                )}
              </Button>
              <span role="status" className="sr-only">
                {isSubmitting ? t("login.status") : ""}
              </span>
            </form>
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
