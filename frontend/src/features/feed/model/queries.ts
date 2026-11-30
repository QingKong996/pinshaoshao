import { useInfiniteQuery, useQuery } from "@tanstack/react-query"
import { getProductDetail, listFeed } from "../api/feed"

export const feedQueryKeys = {
  feed: () => ["feed"] as const,
  product: (productID: number) => ["feed", "product", productID] as const,
}

export function useFeed() {
  return useInfiniteQuery({
    queryKey: feedQueryKeys.feed(),
    queryFn: ({ pageParam }) => listFeed(pageParam),
    initialPageParam: 1,
    getNextPageParam: (lastPage) =>
      lastPage.page < lastPage.total_pages ? lastPage.page + 1 : undefined,
  })
}

export function useProductDetail(productID: number, enabled = true) {
  return useQuery({
    queryKey: feedQueryKeys.product(productID),
    queryFn: () => getProductDetail(productID),
    enabled: enabled && productID > 0,
  })
}
