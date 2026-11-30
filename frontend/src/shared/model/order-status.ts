export type SubOrderStatus =
  | "pending_payment"
  | "awaiting_shipment"
  | "shipped"
  | "completed"
  | "cancelled"

export type StatusBadgeVariant =
  | "default"
  | "secondary"
  | "destructive"
  | "outline"

export function subOrderStatusBadgeVariant(
  status: SubOrderStatus,
): StatusBadgeVariant {
  switch (status) {
    case "pending_payment":
      return "outline"
    case "awaiting_shipment":
      return "default"
    case "shipped":
    case "completed":
      return "secondary"
    case "cancelled":
      return "destructive"
  }
}
