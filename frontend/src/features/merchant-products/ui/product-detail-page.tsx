import { useState } from "react"
import { useTranslation } from "react-i18next"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import { QueryError } from "@/shared/ui/query-error"
import {
  PRODUCT_NOT_FOUND_ERROR,
  describeConsoleError,
} from "../model/errors"
import { useProduct, useProductCategories } from "../model/queries"
import type { CatalogChanged } from "../types"
import {
  ProductDetailBackLink,
  ProductDetailHeader,
} from "./product-detail-header"
import { ProductDetailSkeleton } from "./product-detail-skeleton"
import { ProductFormDialog } from "./product-form-dialog"
import { ProductMeta } from "./product-meta"
import { SKUSection } from "./sku-section"

export default function MerchantConsoleProductDetailPage({
  productID,
  backHref,
  onCatalogChanged,
}: {
  productID: number
  backHref: string
  onCatalogChanged: CatalogChanged
}) {
  const { t } = useTranslation("console")
  const validProductID = Number.isInteger(productID) && productID > 0

  const product = useProduct(productID)
  const categories = useProductCategories(validProductID)

  useDocumentTitle(
    product.data
      ? t("documentTitle.productDetail", { name: product.data.name })
      : t("documentTitle.products"),
  )

  const [productDialogOpen, setProductDialogOpen] = useState(false)

  return (
    <div className="flex flex-col gap-6">
      <ProductDetailBackLink backHref={backHref} />

      {!validProductID ? (
        <QueryError
          title={t("common.loadError")}
          description={describeConsoleError(PRODUCT_NOT_FOUND_ERROR, t)}
        />
      ) : null}

      {validProductID && product.error ? (
        <QueryError
          title={t("common.loadError")}
          description={describeConsoleError(product.error, t)}
          retryLabel={t("common.retry")}
          onRetry={product.refetch}
        />
      ) : null}

      {validProductID && product.isPending ? <ProductDetailSkeleton /> : null}

      {validProductID && product.data ? (
        <>
          <ProductDetailHeader
            product={product.data}
            onEdit={() => setProductDialogOpen(true)}
          />
          <ProductMeta product={product.data} />
          <SKUSection
            productID={productID}
            onCatalogChanged={onCatalogChanged}
          />
        </>
      ) : null}

      <ProductFormDialog
        onCatalogChanged={onCatalogChanged}
        open={productDialogOpen}
        onOpenChange={setProductDialogOpen}
        product={product.data ?? undefined}
        categories={categories.data ?? []}
      />
    </div>
  )
}
