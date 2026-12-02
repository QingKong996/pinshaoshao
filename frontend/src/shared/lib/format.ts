import i18n from "@/shared/i18n/instance"
import { DEFAULT_LANGUAGE } from "@/shared/i18n/config"

const CURRENCY = "CNY"

function resolveLocale(): string {
  return i18n.resolvedLanguage ?? DEFAULT_LANGUAGE
}

export function formatPriceCents(cents: number | string | bigint): string {
  const amount = BigInt(cents)
  const magnitude = amount < 0n ? -amount : amount
  const whole = magnitude / 100n
  const signedWhole = amount < 0n ? (whole === 0n ? -0 : -whole) : whole
  const fraction = String(magnitude % 100n).padStart(2, "0")
  return new Intl.NumberFormat(resolveLocale(), {
    style: "currency",
    currency: CURRENCY,
  }).formatToParts(signedWhole)
    .map((part) => part.type === "fraction" ? fraction : part.value)
    .join("")
}

export function formatPriceRange(
  minCents: number | null,
  maxCents: number | null,
): string | null {
  if (minCents === null || maxCents === null) {
    return null
  }
  if (minCents === maxCents) {
    return formatPriceCents(minCents)
  }
  return `${formatPriceCents(minCents)} – ${formatPriceCents(maxCents)}`
}

export function formatDateTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return new Intl.DateTimeFormat(resolveLocale(), {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(date)
}

export function formatDateTimeSeconds(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }

  const pad = (part: number) => String(part).padStart(2, "0")
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

export function formatSpecs(
  specs: Record<string, string>,
  fallback: string,
): string {
  const entries = Object.entries(specs).sort(([left], [right]) =>
    left.localeCompare(right),
  )
  if (entries.length === 0) {
    return fallback
  }
  return entries.map(([key, value]) => `${key}: ${value}`).join(" / ")
}
