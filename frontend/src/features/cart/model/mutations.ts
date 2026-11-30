import { useMutation, useQueryClient } from "@tanstack/react-query"
import {
  addCartItem,
  removeCartItem,
  updateCartItemQuantity,
} from "../api/cart"
import type { AddCartItemInput } from "../types"
import { cartQueryKeys } from "./queries"

export function useAddCartItem() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: AddCartItemInput) => addCartItem(input),
    onSuccess: () =>
      queryClient.invalidateQueries({
        queryKey: cartQueryKeys.cart(),
      }),
  })
}

export function useUpdateCartItemQuantity() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({
      itemID,
      quantity,
    }: {
      itemID: number
      quantity: number
    }) => updateCartItemQuantity(itemID, quantity),
    onSuccess: () =>
      queryClient.invalidateQueries({
        queryKey: cartQueryKeys.cart(),
      }),
  })
}

export function useRemoveCartItem() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (itemID: number) => removeCartItem(itemID),
    onSuccess: () =>
      queryClient.invalidateQueries({
        queryKey: cartQueryKeys.cart(),
      }),
  })
}
