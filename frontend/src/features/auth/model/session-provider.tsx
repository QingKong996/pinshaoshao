import {
  useCallback,
  useMemo,
  useRef,
  useState,
  type Context,
  type ReactNode,
} from "react"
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
  context: Context<SessionAuthContextValue<TRegister> | null>
  storageKey: string
  login: (credentials: LoginRequest) => Promise<TokenResponse>
  register: (details: TRegister) => Promise<TokenResponse>
  logout: (token: string) => Promise<void>
}

export function createSessionAuth<TRegister extends { username: string }>(
  config: SessionAuthConfig<TRegister>,
) {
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

  function Provider({
    children,
    onBeforeSessionChange,
  }: {
    children: ReactNode
    onBeforeSessionChange: () => void
  }) {
    const [session, setSession] = useState<Session | null>(readStoredSession)
    const currentSession = useRef(session)

    const replaceSession = useCallback((next: Session | null) => {
      currentSession.current = next
      onBeforeSessionChange()
      writeStoredSession(next)
      setSession(next)
    }, [onBeforeSessionChange])

    const signIn = useCallback(async (credentials: LoginRequest) => {
      const { token } = await config.login(credentials)
      replaceSession({ token, username: credentials.username })
    }, [replaceSession])

    const signUp = useCallback(async (details: TRegister) => {
      const { token } = await config.register(details)
      replaceSession({ token, username: details.username })
    }, [replaceSession])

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

    const expireSession = useCallback((token: string) => {
      if (currentSession.current?.token !== token) {
        return false
      }
      replaceSession(null)
      return true
    }, [replaceSession])

    const value = useMemo<SessionAuthContextValue<TRegister>>(
      () => ({ session, signIn, signUp, signOut, expireSession }),
      [session, signIn, signUp, signOut, expireSession],
    )

    return (
      <config.context.Provider value={value}>
        {children}
      </config.context.Provider>
    )
  }

  return { Provider }
}
