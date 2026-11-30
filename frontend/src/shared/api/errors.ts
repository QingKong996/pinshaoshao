import { ApiError } from "./client"

export type StatusErrorMessage =
  | string
  | ((error: ApiError) => string | undefined)

export type ApiErrorMessages = {
  unknown: string
  network: string
  fallback?: string
  statuses?: Partial<Record<number, StatusErrorMessage>>
}

export function describeApiError(
  error: unknown,
  messages: ApiErrorMessages,
): string {
  if (!(error instanceof ApiError)) {
    return messages.unknown
  }
  if (error.status === 0) {
    return messages.network
  }

  const fallback = messages.fallback ?? messages.unknown
  const handler = messages.statuses?.[error.status]
  if (typeof handler === "function") {
    return handler(error) ?? fallback
  }
  return handler ?? fallback
}
