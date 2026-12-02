import { useState } from "react"
import {
  ArrowLeft,
  FolderTree,
  Package,
  Warehouse,
} from "lucide-react"
import { useTranslation } from "react-i18next"
import { Link, Navigate, useParams } from "react-router"
import { cn } from "cn"
import { formatDateTimeSeconds } from "@/shared/lib/format"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import { Button } from "@/shared/ui/button"
import { buttonVariants } from "@/shared/ui/button-variants"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/shared/ui/card"
import { ConfirmDialog } from "@/shared/ui/confirm-dialog"
import { PageHeader } from "@/shared/ui/page-header"
import { QueryError } from "@/shared/ui/query-error"
import { Skeleton } from "@/shared/ui/skeleton"
import { AccountStatusBadge } from "./account-status-badge"
import { ShopCategoriesSection } from "./shop-categories-section"
import { ShopInventorySection } from "./shop-inventory-section"
import { ShopProductsSection } from "./shop-products-section"
import { describeAdminError } from "../model/errors"
import { useUpdateAccountStatus } from "../model/mutations"
import { useAdminShop } from "../model/queries"
import type { AdminShop } from "../types"

type ShopSection = "products" | "categories" | "inventory"

export default function AdminShopDetailPage() {
  const { t } = useTranslation("admin")
  const params = useParams()
  const shopID = Number(params.shopID)
  const isValidShopID = Number.isInteger(shopID) && shopID > 0
  const shopQuery = useAdminShop(shopID)
  const updateStatus = useUpdateAccountStatus("shops")
  const [activeSection, setActiveSection] = useState<ShopSection>("products")
  const [statusDialogOpen, setStatusDialogOpen] = useState(false)

  useDocumentTitle(
    shopQuery.data
      ? t("documentTitle.shopDetail", { name: shopQuery.data.name })
      : t("nav.shopDetail"),
  )

  if (!isValidShopID) {
    return <Navigate to="/admin/shops" replace />
  }

  if (shopQuery.error && !shopQuery.data) {
    return (
      <div className="flex flex-col gap-6">
        <Button
          variant="ghost"
          size="sm"
          className="w-fit"
          nativeButton={false}
          render={<Link to="/admin/shops" />}
        >
          <ArrowLeft aria-hidden />
          {t("shopDetail.back")}
        </Button>
        <QueryError
          title={t("common.loadError")}
          description={describeAdminError(shopQuery.error, t)}
          retryLabel={t("common.retry")}
          onRetry={shopQuery.refetch}
        />
      </div>
    )
  }

  if (shopQuery.isPending || !shopQuery.data) {
    return <ShopDetailSkeleton />
  }

  const shop = shopQuery.data
  const willBan = shop.status === "active"
  const dialogMode = willBan ? "ban" : "activate"

  function confirmStatusChange() {
    const nextStatus = shop.status === "active" ? "banned" : "active"
    updateStatus.mutate(
      { id: shop.id, status: nextStatus },
      {
        onSettled: () => setStatusDialogOpen(false),
      },
    )
  }

  return (
    <div className="flex flex-col gap-6">
      <Button
        variant="ghost"
        size="sm"
        className="w-fit"
        nativeButton={false}
        render={<Link to="/admin/shops" />}
      >
        <ArrowLeft aria-hidden />
        {t("shopDetail.back")}
      </Button>

      <PageHeader
        title={shop.name || shop.username}
        actions={
          <Button
            variant={willBan ? "destructive" : "default"}
            onClick={() => {
              updateStatus.reset()
              setStatusDialogOpen(true)
            }}
          >
            {willBan ? t("shops.actions.ban") : t("shops.actions.unban")}
          </Button>
        }
      />

      {updateStatus.error ? (
        <QueryError
          title={t("common.actionError")}
          description={describeAdminError(updateStatus.error, t)}
        />
      ) : null}

      <ShopOverview shop={shop} />

      <div
        role="tablist"
        aria-label={t("nav.shopDetail")}
        className="flex flex-wrap gap-1 rounded-xl bg-muted p-1"
      >
        <SectionTab
          active={activeSection === "products"}
          icon={Package}
          label={t("shopDetail.tabs.products")}
          onClick={() => setActiveSection("products")}
        />
        <SectionTab
          active={activeSection === "categories"}
          icon={FolderTree}
          label={t("shopDetail.tabs.categories")}
          onClick={() => setActiveSection("categories")}
        />
        <SectionTab
          active={activeSection === "inventory"}
          icon={Warehouse}
          label={t("shopDetail.tabs.inventory")}
          onClick={() => setActiveSection("inventory")}
        />
      </div>

      {activeSection === "products" ? (
        <ShopProductsSection shopID={shop.id} />
      ) : null}
      {activeSection === "categories" ? (
        <ShopCategoriesSection shopID={shop.id} />
      ) : null}
      {activeSection === "inventory" ? (
        <ShopInventorySection shopID={shop.id} />
      ) : null}

      <ConfirmDialog
        open={statusDialogOpen}
        title={t(`shopDetail.statusDialog.${dialogMode}.title`, {
          name: shop.name || shop.username,
        })}
        description={t(`shopDetail.statusDialog.${dialogMode}.description`)}
        cancelLabel={t("common.cancel")}
        confirmLabel={t(`shopDetail.statusDialog.${dialogMode}.confirm`)}
        confirmVariant={willBan ? "destructive" : "default"}
        isPending={updateStatus.isPending}
        onClose={() => setStatusDialogOpen(false)}
        onConfirm={confirmStatusChange}
      />
    </div>
  )
}

function SectionTab({
  active,
  icon: Icon,
  label,
  onClick,
}: {
  active: boolean
  icon: typeof Package
  label: string
  onClick: () => void
}) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      onClick={onClick}
      className={cn(
        buttonVariants({
          variant: active ? "default" : "ghost",
          size: "sm",
        }),
      )}
    >
      <Icon aria-hidden />
      {label}
    </button>
  )
}

function ShopOverview({ shop }: { shop: AdminShop }) {
  const { t } = useTranslation("admin")
  const stats = [
    {
      label: t("shopDetail.stats.products"),
      value: shop.product_count,
    },
    {
      label: t("shopDetail.stats.onShelf"),
      value: shop.on_shelf_product_count,
    },
    {
      label: t("shopDetail.stats.skus"),
      value: shop.sku_count,
    },
  ]
  const meta = [
    { label: t("shopDetail.meta.username"), value: shop.username },
    { label: t("shopDetail.meta.shopName"), value: shop.name || "—" },
    { label: t("shopDetail.meta.email"), value: shop.email || "—" },
  ]

  return (
    <div className="grid gap-4 xl:grid-cols-3">
      <Card className="xl:col-span-2">
        <CardHeader>
          <CardTitle>{shop.name || shop.username}</CardTitle>
          <CardDescription>
            {shop.description || t("common.noDescription")}
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-5">
          <div className="flex items-center gap-2 text-sm">
            <span className="text-muted-foreground">
              {t("shopDetail.meta.status")}
            </span>
            <AccountStatusBadge status={shop.status} />
          </div>
          <dl className="grid gap-4 sm:grid-cols-2">
            {meta.map((item) => (
              <div key={item.label} className="flex flex-col gap-1">
                <dt className="text-xs text-muted-foreground">
                  {item.label}
                </dt>
                <dd className="truncate text-sm">{item.value}</dd>
              </div>
            ))}
            <div className="flex flex-col gap-1">
              <dt className="text-xs text-muted-foreground">
                {t("shopDetail.meta.createdAt")}
              </dt>
              <dd className="text-sm tabular-nums">
                {formatDateTimeSeconds(shop.created_at)}
              </dd>
            </div>
            <div className="flex flex-col gap-1">
              <dt className="text-xs text-muted-foreground">
                {t("shopDetail.meta.updatedAt")}
              </dt>
              <dd className="text-sm tabular-nums">
                {formatDateTimeSeconds(shop.updated_at)}
              </dd>
            </div>
          </dl>
        </CardContent>
      </Card>

      <div className="grid gap-3 sm:grid-cols-3 xl:grid-cols-1">
        {stats.map((stat) => (
          <Card key={stat.label} size="sm">
            <CardHeader>
              <CardDescription>{stat.label}</CardDescription>
            </CardHeader>
            <CardContent className="text-2xl font-semibold tracking-tight tabular-nums">
              {stat.value}
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}

function ShopDetailSkeleton() {
  return (
    <div className="flex flex-col gap-6">
      <Skeleton className="h-7 w-32" />
      <Skeleton className="h-9 w-64" />
      <div className="grid gap-4 xl:grid-cols-3">
        <Card className="xl:col-span-2">
          <CardHeader>
            <Skeleton className="h-6 w-48" />
            <Skeleton className="h-4 w-full max-w-md" />
          </CardHeader>
          <CardContent className="grid gap-4 sm:grid-cols-2">
            {Array.from({ length: 6 }, (_, index) => (
              <div key={index} className="flex flex-col gap-2">
                <Skeleton className="h-3 w-20" />
                <Skeleton className="h-4 w-36" />
              </div>
            ))}
          </CardContent>
        </Card>
        <div className="grid gap-3 sm:grid-cols-3 xl:grid-cols-1">
          {Array.from({ length: 3 }, (_, index) => (
            <Card key={index} size="sm">
              <CardHeader>
                <Skeleton className="h-4 w-24" />
              </CardHeader>
              <CardContent>
                <Skeleton className="h-8 w-16" />
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </div>
  )
}
