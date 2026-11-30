import { useParams } from "react-router"
import { useAuth } from "@/features/auth"
import { useAddCartItem } from "@/features/cart"
import { ProductDetailPage, ProductSignedOut } from "@/features/feed"

export function ProductDetailRoute() {
  const { session } = useAuth()
  const { productID } = useParams()

  if (!session) {
    return <ProductSignedOut />
  }

  return <SignedInProductDetail productID={Number(productID)} />
}

function SignedInProductDetail({ productID }: { productID: number }) {
  const addToCart = useAddCartItem()

  return (
    <ProductDetailPage
      productID={productID}
      onAddToCart={async (skuID, quantity) => {
        await addToCart.mutateAsync({ sku_id: skuID, quantity })
      }}
    />
  )
}
