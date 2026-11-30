import { createApiClient } from "@/shared/api/client"

export type MockSession = {
  token: string
  username: string
}

export const MOCK_SESSION_REJECTED_EVENT = "mock-session-rejected"

export function readMockSession(storageKey: string): MockSession | null {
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
      return
    }
    sessionStorage.removeItem(storageKey)
  } catch {
    return
  }
}

export function createMockApiClient(baseURL: string, storageKey: string) {
  return createApiClient({
    baseURL,
    getToken: () => readMockSession(storageKey)?.token,
    onUnauthorized: () => {
      writeMockSession(storageKey, null)
      window.dispatchEvent(
        new CustomEvent(MOCK_SESSION_REJECTED_EVENT, {
          detail: storageKey,
        }),
      )
    },
  })
}
