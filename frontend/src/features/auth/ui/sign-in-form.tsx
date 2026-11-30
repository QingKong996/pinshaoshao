import { useState } from "react"
import { zodResolver } from "@hookform/resolvers/zod"
import { useForm } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { Navigate } from "react-router"
import { FieldGroup } from "@/shared/ui/field"
import { describeAuthError, type AuthAudience } from "../model/errors"
import {
  signInSchema,
  translateAuthValidationMessage,
  type SignInValues,
} from "../model/schemas"
import { useAuth, useMerchantAuth } from "../model/session-provider"
import type { LoginRequest } from "../types"
import { AuthErrorAlert } from "./auth-error-alert"
import { AuthSubmitButton, AuthTextField } from "./auth-form-controls"

const INITIAL_VALUES: SignInValues = {
  username: "",
  password: "",
}

type SessionSignInFormProps = {
  hasSession: boolean
  onSignIn: (credentials: LoginRequest) => Promise<void>
  redirectTo: string
  audience: AuthAudience
  idPrefix: string
  usernameLabel: string
  submitLabel: string
  submittingLabel: string
  statusLabel: string
}

function SessionSignInForm({
  hasSession,
  onSignIn,
  redirectTo,
  audience,
  idPrefix,
  usernameLabel,
  submitLabel,
  submittingLabel,
  statusLabel,
}: SessionSignInFormProps) {
  const { t } = useTranslation()
  const [serverError, setServerError] = useState<unknown>(null)

  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<SignInValues>({
    resolver: zodResolver(signInSchema),
    defaultValues: INITIAL_VALUES,
  })

  async function onSubmit(values: SignInValues) {
    setServerError(null)
    try {
      await onSignIn(values)
    } catch (error) {
      setServerError(error)
    }
  }

  function clearServerError() {
    setServerError(null)
  }

  if (hasSession) {
    return <Navigate to={redirectTo} replace />
  }

  return (
    <form
      noValidate
      aria-busy={isSubmitting}
      onSubmit={handleSubmit(onSubmit)}
      className="flex flex-col gap-5"
    >
      {serverError ? (
        <AuthErrorAlert
          message={describeAuthError(serverError, "login", audience, t)}
        />
      ) : null}

      <FieldGroup>
        <AuthTextField
          id={`${idPrefix}-username`}
          label={usernameLabel}
          autoComplete="username"
          autoCapitalize="none"
          autoFocus
          spellCheck={false}
          error={translateAuthValidationMessage(errors.username?.message, t)}
          registerProps={register("username", {
            onChange: clearServerError,
          })}
        />
        <AuthTextField
          id={`${idPrefix}-password`}
          label={t("auth:fields.password")}
          type="password"
          autoComplete="current-password"
          error={translateAuthValidationMessage(errors.password?.message, t)}
          registerProps={register("password", {
            onChange: clearServerError,
          })}
        />
      </FieldGroup>

      <AuthSubmitButton
        isSubmitting={isSubmitting}
        label={submitLabel}
        submittingLabel={submittingLabel}
        statusLabel={statusLabel}
      />
    </form>
  )
}

export function SignInForm() {
  const { t } = useTranslation()
  const { session, signIn } = useAuth()

  return (
    <SessionSignInForm
      hasSession={session !== null}
      onSignIn={signIn}
      redirectTo="/"
      audience="user"
      idPrefix="signin"
      usernameLabel={t("auth:fields.username")}
      submitLabel={t("auth:signIn.submit")}
      submittingLabel={t("auth:signIn.submitting")}
      statusLabel={t("auth:signIn.status")}
    />
  )
}

export function MerchantSignInForm({ redirectTo }: { redirectTo: string }) {
  const { t } = useTranslation()
  const { session, signIn } = useMerchantAuth()

  return (
    <SessionSignInForm
      hasSession={session !== null}
      onSignIn={signIn}
      redirectTo={redirectTo}
      audience="merchant"
      idPrefix="merchant-signin"
      usernameLabel={t("auth:merchant.fields.username")}
      submitLabel={t("auth:merchant.signIn.submit")}
      submittingLabel={t("auth:merchant.signIn.submitting")}
      statusLabel={t("auth:merchant.signIn.status")}
    />
  )
}
