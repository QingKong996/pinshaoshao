import { describeApiError } from "@/shared/api/errors"

export function describeMockStatusError(
  error: unknown,
  messages: {
    unknown: string
    network: string
    statuses: Partial<Record<number, string>>
  },
) {
  return describeApiError(error, messages)
}
