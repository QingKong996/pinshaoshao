import { useMutation, useQueryClient } from "@tanstack/react-query"
import {
  addCartItem,
  removeCartItem,
  updateCartItemQuantity,
} from "../api/cart"
import type { AddCartItemInput, CartItem } from "../types"
import { cartQueryKeys } from "./queries"

export function useAddCartItem() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: AddCartItemInput) => addCartItem(input),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: cartQueryKeys.cart() }),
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
    onSuccess: async (item) => {
      await queryClient.cancelQueries({ queryKey: cartQueryKeys.cart() })
      queryClient.setQueryData<CartItem[]>(cartQueryKeys.cart(), (items) =>
        items?.map((current) => current.id === item.id ? item : current),
      )
      await queryClient.invalidateQueries({ queryKey: cartQueryKeys.cart() })
    },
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
