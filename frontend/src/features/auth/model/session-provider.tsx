import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type Context,
  type ReactNode,
} from "react"
import {
  registerTokenProvider,
  type AuthScope,
} from "@/shared/api/client"
import {
  merchantLogin,
  merchantLogout,
  merchantRegister,
} from "../api/merchant"
import { login, logout, register } from "../api/user"
import type {
  LoginRequest,
  MerchantRegisterRequest,
  RegisterRequest,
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

export type SessionAuthBundle<TRegister> = {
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

  function readStoredSession(): Session | null {
    try {
      const raw = localStorage.getItem(config.storageKey)
      if (!raw) {
        return null
      }
      const parsed = JSON.parse(raw) as Partial<Session>
      if (
        typeof parsed.token !== "string" ||
        !parsed.token ||
        typeof parsed.username !== "string" ||
        !parsed.username
      ) {
        return null
      }
      return { token: parsed.token, username: parsed.username }
    } catch {
      return null
    }
  }

  function writeStoredSession(session: Session | null) {
    try {
      if (session) {
        localStorage.setItem(config.storageKey, JSON.stringify(session))
        return
      }
      localStorage.removeItem(config.storageKey)
    } catch {
      // Keep the in-memory session when persistent storage is unavailable.
    }
  }

  let activeToken: string | null = null
  registerTokenProvider(config.authScope, () => activeToken)

  function Provider({
    children,
    onBeforeSessionChange,
  }: {
    children: ReactNode
    onBeforeSessionChange: () => void
  }) {
    const [session, setSession] = useState<Session | null>(() => {
      const initial = readStoredSession()
      activeToken = initial?.token ?? null
      return initial
    })
    const currentSession = useRef(session)

    useEffect(() => {
      activeToken = currentSession.current?.token ?? null
      const unregister = registerTokenProvider(
        config.authScope,
        () => activeToken,
      )
      return () => {
        activeToken = null
        unregister()
      }
    }, [])

    const replaceSession = useCallback(
      (next: Session | null) => {
        currentSession.current = next
        activeToken = next?.token ?? null
        onBeforeSessionChange()
        writeStoredSession(next)
        setSession(next)
      },
      [onBeforeSessionChange],
    )

    const signIn = useCallback(
      async (credentials: LoginRequest) => {
        const { token } = await config.login(credentials)
        replaceSession({ token, username: credentials.username })
      },
      [replaceSession],
    )

    const signUp = useCallback(
      async (details: TRegister) => {
        const { token } = await config.register(details)
        replaceSession({ token, username: details.username })
      },
      [replaceSession],
    )

    const signOut = useCallback(async () => {
      const token = currentSession.current?.token
      replaceSession(null)
      if (!token) {
        return
      }
      try {
        await config.logout(token)
      } catch {
        // The local session is already cleared.
      }
    }, [replaceSession])

    const expireSession = useCallback(
      (token: string) => {
        if (currentSession.current?.token !== token) {
          return false
        }
        replaceSession(null)
        return true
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

const userAuth = createSessionAuth<RegisterRequest>({
  name: "UserAuthProvider",
  authScope: "buyer",
  storageKey: "pinshaoshao.session",
  login,
  register,
  logout,
})

const merchantAuth = createSessionAuth<MerchantRegisterRequest>({
  name: "MerchantAuthProvider",
  authScope: "merchant",
  storageKey: "pinshaoshao.merchant-session",
  login: merchantLogin,
  register: merchantRegister,
  logout: merchantLogout,
})

export const UserAuthContext = userAuth.Context
export const UserAuthProvider = userAuth.Provider
export const useAuth = userAuth.useAuth

export const MerchantAuthContext = merchantAuth.Context
export const MerchantAuthProvider = merchantAuth.Provider
export const useMerchantAuth = merchantAuth.useAuth
export const useMerchantSession = merchantAuth.useRequiredSession
