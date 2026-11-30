import { buyerApiClient } from "@/shared/api/client"
import type { AddCartItemInput, CartItem } from "../types"

export async function listCart() {
  const { data } = await buyerApiClient.get<CartItem[]>("/cart")
  return data
}

export async function addCartItem(input: AddCartItemInput) {
  const { data } = await buyerApiClient.post<CartItem>("/cart/items", input)
  return data
}

export async function updateCartItemQuantity(itemID: number, quantity: number) {
  const { data } = await buyerApiClient.patch<CartItem>(
    `/cart/items/${itemID}`,
    { quantity },
  )
  return data
}

export async function removeCartItem(itemID: number) {
  await buyerApiClient.delete(`/cart/items/${itemID}`)
}
