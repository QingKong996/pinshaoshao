import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  type Context,
  type ReactNode,
} from "react"
import type { AuthScope } from "@/shared/api/client"
import { createSessionState } from "@/shared/hooks/use-session-state"
import type {
  LoginRequest,
  SessionAuthContextValue,
  TokenResponse,
} from "../types"

type Session = {
  token: string
  username: string
}

type SessionAuthConfig<TRegister extends { username: string }> = {
  name: string
  authScope: AuthScope
  storageKey: string
  login: (credentials: LoginRequest) => Promise<TokenResponse>
  register: (details: TRegister) => Promise<TokenResponse>
  logout: (token: string) => Promise<void>
}

type SessionAuthBundle<TRegister> = {
  Context: Context<SessionAuthContextValue<TRegister> | null>
  Provider: (props: {
    children: ReactNode
    onBeforeSessionChange: () => void
  }) => ReactNode
  useAuth: () => SessionAuthContextValue<TRegister>
  useRequiredSession: () => Session
}

export function createSessionAuth<TRegister extends { username: string }>(
  config: SessionAuthConfig<TRegister>,
): SessionAuthBundle<TRegister> {
  const Context = createContext<SessionAuthContextValue<TRegister> | null>(null)

  const useSessionState = createSessionState(config)

  function Provider({
    children,
    onBeforeSessionChange,
  }: {
    children: ReactNode
    onBeforeSessionChange: () => void
  }) {
    const { session, replaceSession, signIn, signOut, expireSession } =
      useSessionState(onBeforeSessionChange)

    const signUp = useCallback(
      async (details: TRegister) => {
        const { token } = await config.register(details)
        replaceSession({ token, username: details.username })
      },
      [replaceSession],
    )

    const value = useMemo<SessionAuthContextValue<TRegister>>(
      () => ({ session, signIn, signUp, signOut, expireSession }),
      [session, signIn, signUp, signOut, expireSession],
    )

    return <Context.Provider value={value}>{children}</Context.Provider>
  }

  function useAuth() {
    const context = useContext(Context)
    if (!context) {
      throw new Error(`useAuth must be used within a ${config.name}`)
    }
    return context
  }

  function useRequiredSession(): Session {
    const { session } = useAuth()
    if (!session) {
      throw new Error(`${config.name} requires an authenticated session`)
    }
    return session
  }

  return { Context, Provider, useAuth, useRequiredSession }
}
