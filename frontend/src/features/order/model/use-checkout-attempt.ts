import { useCallback, useRef, useState } from "react"
import {
  readCheckoutAttempt,
  saveCheckoutAttempt,
  type CheckoutAttempt,
} from "./direct-checkout-attempt"

type ResolveOptions = {
  startNew?: boolean
  requireExisting?: boolean
}

export type ResolveCheckoutAttemptResult =
  | { status: "ready"; attempt: CheckoutAttempt }
  | { status: "mismatch" }
  | { status: "blocked" }

export function useCheckoutAttempt(storageKey?: string) {
  const [attempt, setAttempt] = useState<CheckoutAttempt | null>(() =>
    storageKey ? readCheckoutAttempt(storageKey) : null,
  )
  const [mismatch, setMismatch] = useState(false)
  const currentAttempt = useRef(attempt)

  const replaceAttempt = useCallback(
    (next: CheckoutAttempt | null) => {
      currentAttempt.current = next
      setAttempt(next)
      if (storageKey) {
        saveCheckoutAttempt(storageKey, next)
      }
    },
    [storageKey],
  )

  const resolveAttempt = useCallback(
    (
      signature: string,
      { startNew = false, requireExisting = false }: ResolveOptions = {},
    ): ResolveCheckoutAttemptResult => {
      const stored = storageKey ? readCheckoutAttempt(storageKey) : null
      const pending = stored ?? currentAttempt.current
      if (requireExisting && (startNew || !pending)) {
        return { status: "blocked" }
      }
      if (!startNew && pending && pending.signature !== signature) {
        currentAttempt.current = pending
        setAttempt(pending)
        setMismatch(true)
        return { status: "mismatch" }
      }

      const next = {
        signature,
        key:
          !startNew && pending?.signature === signature
            ? pending.key
            : crypto.randomUUID(),
      }
      replaceAttempt(next)
      setMismatch(false)
      return { status: "ready", attempt: next }
    },
    [replaceAttempt, storageKey],
  )

  const completeAttempt = useCallback(
    (checkoutKey: string) => {
      if (
        storageKey &&
        readCheckoutAttempt(storageKey)?.key === checkoutKey
      ) {
        saveCheckoutAttempt(storageKey, null)
      }
      if (currentAttempt.current?.key === checkoutKey) {
        currentAttempt.current = null
        setAttempt(null)
      }
    },
    [storageKey],
  )

  return {
    attempt,
    mismatch,
    resolveAttempt,
    completeAttempt,
  }
}
