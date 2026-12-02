import { useInfiniteQuery, useQuery } from "@tanstack/react-query"
import { getProductDetail, listFeed } from "../api/feed"

export const feedQueryKeys = {
  feed: () => ["feed"] as const,
  product: (productID: number) => ["feed", "product", productID] as const,
}

export function useFeed() {
  const firstPage: { page: number; afterProductID?: number } = { page: 1 }
  return useInfiniteQuery({
    queryKey: feedQueryKeys.feed(),
    queryFn: ({ pageParam }) => listFeed(pageParam.page, pageParam.afterProductID),
    initialPageParam: firstPage,
    getNextPageParam: (lastPage) => {
      if (lastPage.next_product_id === null) {
        return undefined
      }
      if (lastPage.next_product_id !== undefined) {
        return { page: lastPage.page + 1, afterProductID: lastPage.next_product_id }
      }
      return lastPage.page < lastPage.total_pages ? { page: lastPage.page + 1 } : undefined
    },
  })
}

export function useProductDetail(productID: number, enabled = true) {
  return useQuery({
    queryKey: feedQueryKeys.product(productID),
    queryFn: () => getProductDetail(productID),
    enabled: enabled && productID > 0,
  })
}
