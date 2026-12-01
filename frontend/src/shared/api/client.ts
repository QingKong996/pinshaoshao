import axios, { type AxiosInstance } from "axios"

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL ?? "/api/v1"

type ErrorResponse = {
  error: string
}

export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = "ApiError"
    this.status = status
  }
}

export type ApiClientOptions = {
  baseURL: string
  getToken?: () => string | null | undefined
  onUnauthorized?: (token: string | undefined) => void
  withCredentials?: boolean
}

export function createApiClient(options: ApiClientOptions): AxiosInstance {
  const client = axios.create({
    baseURL: options.baseURL,
    withCredentials: options.withCredentials,
    headers: {
      "Content-Type": "application/json",
    },
  })

  if (options.getToken) {
    const getToken = options.getToken
    client.interceptors.request.use((config) => {
      const token = getToken()
      if (token) {
        const headers = axios.AxiosHeaders.from(config.headers)
        if (!headers.get("Authorization")) {
          headers.set("Authorization", `Bearer ${token}`)
          config.headers = headers
        }
      }
      return config
    })
  }

  client.interceptors.response.use(
    (response) => response,
    (error: unknown) => {
      if (!axios.isAxiosError(error)) {
        return Promise.reject(error)
      }

      const status = error.response?.status ?? 0
      const body = error.response?.data as Partial<ErrorResponse> | undefined
      let message =
        status === 0 ? "network error" : `request failed with status ${status}`
      if (typeof body?.error === "string" && body.error) {
        message = body.error
      }

      if (status === 401 && options.onUnauthorized) {
        const authorization = axios.AxiosHeaders.from(
          error.config?.headers,
        ).get("Authorization")
        const token =
          typeof authorization === "string"
            ? /^Bearer\s+(.+)$/i.exec(authorization.trim())?.[1]
            : undefined
        options.onUnauthorized(token)
      }

      return Promise.reject(new ApiError(status, message))
    },
  )

  return client
}

export type AuthScope = "buyer" | "merchant" | "admin"

type TokenProvider = () => string | null | undefined
type UnauthorizedListener = (token: string) => void

const tokenProviders: Partial<Record<AuthScope, TokenProvider>> = {}
const unauthorizedListeners = new Set<UnauthorizedListener>()

export function registerTokenProvider(
  scope: AuthScope,
  provider: TokenProvider,
): () => void {
  tokenProviders[scope] = provider
  return () => {
    if (tokenProviders[scope] === provider) {
      delete tokenProviders[scope]
    }
  }
}

// Lets the active session provider clear a stale session when the API rejects its token.
export function onUnauthorized(listener: UnauthorizedListener): () => void {
  unauthorizedListeners.add(listener)
  return () => {
    unauthorizedListeners.delete(listener)
  }
}

function notifyUnauthorized(token: string | undefined) {
  if (!token) {
    return
  }
  for (const listener of unauthorizedListeners) {
    listener(token)
  }
}

export const apiClient = createApiClient({
  baseURL: API_BASE_URL,
  onUnauthorized: notifyUnauthorized,
})

export const buyerApiClient = createApiClient({
  baseURL: API_BASE_URL,
  getToken: () => tokenProviders.buyer?.(),
  onUnauthorized: notifyUnauthorized,
})

export const merchantApiClient = createApiClient({
  baseURL: API_BASE_URL,
  getToken: () => tokenProviders.merchant?.(),
  onUnauthorized: notifyUnauthorized,
})

export const adminApiClient = createApiClient({
  baseURL: API_BASE_URL,
  getToken: () => tokenProviders.admin?.(),
  onUnauthorized: notifyUnauthorized,
})
