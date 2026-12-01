import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react"
import { registerTokenProvider } from "@/shared/api/client"
import { adminLogin, adminLogout } from "../api/admin"
import type { AdminLoginRequest, AdminSession } from "../types"
import {
  AdminAuthContext,
  type AdminAuthContextValue,
} from "./session-context"

const STORAGE_KEY = "pinshaoshao.admin-session"

let activeToken: string | null = null
registerTokenProvider("admin", () => activeToken)

function readStoredSession(): AdminSession | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) {
      return null
    }
    const parsed = JSON.parse(raw) as Partial<AdminSession>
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

function writeStoredSession(session: AdminSession | null) {
  try {
    if (session) {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(session))
      return
    }
    localStorage.removeItem(STORAGE_KEY)
  } catch {
    // Keep the in-memory session when persistent storage is unavailable.
  }
}

export function AdminAuthProvider({
  children,
  onBeforeSessionChange,
}: {
  children: ReactNode
  onBeforeSessionChange: () => void
}) {
  const [session, setSession] = useState<AdminSession | null>(() => {
    const initial = readStoredSession()
    activeToken = initial?.token ?? null
    return initial
  })
  const currentSession = useRef(session)

  useEffect(() => {
    activeToken = currentSession.current?.token ?? null
    const unregister = registerTokenProvider("admin", () => activeToken)
    return () => {
      activeToken = null
      unregister()
    }
  }, [])

  const replaceSession = useCallback(
    (next: AdminSession | null) => {
      currentSession.current = next
      activeToken = next?.token ?? null
      onBeforeSessionChange()
      writeStoredSession(next)
      setSession(next)
    },
    [onBeforeSessionChange],
  )

  const signIn = useCallback(
    async (credentials: AdminLoginRequest) => {
      const { token } = await adminLogin(credentials)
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
      await adminLogout(token)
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

  const value = useMemo<AdminAuthContextValue>(
    () => ({ session, signIn, signOut, expireSession }),
    [session, signIn, signOut, expireSession],
  )

  return (
    <AdminAuthContext.Provider value={value}>
      {children}
    </AdminAuthContext.Provider>
  )
}
