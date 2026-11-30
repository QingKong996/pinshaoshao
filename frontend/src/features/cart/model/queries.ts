import { useQuery } from "@tanstack/react-query"
import { listCart } from "../api/cart"

export const cartQueryKeys = {
  cart: () => ["cart"] as const,
}

export function useCart(enabled = true) {
  return useQuery({
    queryKey: cartQueryKeys.cart(),
    queryFn: listCart,
    enabled,
  })
}
