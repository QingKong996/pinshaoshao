import { useCallback, useEffect, useRef, useState } from "react"
import { registerTokenProvider, type AuthScope } from "@/shared/api/client"

type Session = { token: string; username: string }
type Credentials = { username: string; password: string }

export function createSessionState(config: {
  authScope: AuthScope
  storageKey: string
  login: (credentials: Credentials) => Promise<{ token: string }>
  logout: (token: string) => Promise<void>
}) {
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

  return function useSessionState(onBeforeSessionChange: () => void) {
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
      async (credentials: Credentials) => {
        const { token } = await config.login(credentials)
        replaceSession({ token, username: credentials.username })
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

    return { session, signIn, signOut, expireSession, replaceSession }
  }
}
