import type { CartItem } from "../types"

export function cartSelectionSnapshot(items: readonly CartItem[]): string {
  return JSON.stringify(
    [...items]
      .sort((left, right) => left.id - right.id)
      .map(({ id, sku_id, quantity, unit_price_cents }) => [
        id,
        sku_id,
        quantity,
        unit_price_cents,
      ]),
  )
}

export function summarizeSelection(
  items: CartItem[],
  selectedIDs: ReadonlySet<number>,
) {
  return items.reduce(
    (summary, item) => {
      if (
        item.availability !== "available" ||
        !selectedIDs.has(item.id)
      ) {
        return summary
      }
      summary.count += 1
      summary.subtotalCents += BigInt(item.line_total_cents)
      return summary
    },
    { count: 0, subtotalCents: 0n },
  )
}
