import { createApiClient } from "@/shared/api/client"

export type MockSession = {
  token: string
  username: string
}

export const MOCK_SESSION_REJECTED_EVENT = "mock-session-rejected"

const unpersistedSessions = new Map<string, MockSession | null>()

export function readMockSession(storageKey: string): MockSession | null {
  if (unpersistedSessions.has(storageKey)) {
    return unpersistedSessions.get(storageKey) ?? null
  }
  try {
    const raw = sessionStorage.getItem(storageKey)
    if (!raw) {
      return null
    }
    const parsed = JSON.parse(raw) as Partial<MockSession>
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

export function writeMockSession(
  storageKey: string,
  session: MockSession | null,
) {
  try {
    if (session) {
      sessionStorage.setItem(storageKey, JSON.stringify(session))
    } else {
      sessionStorage.removeItem(storageKey)
    }
    unpersistedSessions.delete(storageKey)
  } catch {
    unpersistedSessions.set(storageKey, session)
  }
}

export function createMockApiClient(baseURL: string, storageKey: string) {
  return createApiClient({
    baseURL,
    getToken: () => readMockSession(storageKey)?.token,
    onUnauthorized: (token) => {
      if (!token || readMockSession(storageKey)?.token !== token) {
        return
      }
      writeMockSession(storageKey, null)
      window.dispatchEvent(
        new CustomEvent(MOCK_SESSION_REJECTED_EVENT, {
          detail: storageKey,
        }),
      )
    },
  })
}
