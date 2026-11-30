import { useDeferredValue, useMemo, useState } from "react"
import { AlertCircle, Plus } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Alert, AlertDescription, AlertTitle } from "@/shared/ui/alert"
import { Button } from "@/shared/ui/button"
import { Card } from "@/shared/ui/card"
import { ConfirmDialog } from "@/shared/ui/confirm-dialog"
import { PageHeader } from "@/shared/ui/page-header"
import { QueryError } from "@/shared/ui/query-error"
import { SearchInput } from "@/shared/ui/search-input"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import type { CatalogChanged, ProductCategory } from "../types"
import { useDeleteProductCategory } from "../model/mutations"
import { describeConsoleError } from "../model/errors"
import { useProductCategories } from "../model/queries"
import { CategoriesTable } from "./categories-table"
import { CategoryFormDialog } from "./category-form-dialog"

const EMPTY_CATEGORIES: ProductCategory[] = []

export default function MerchantConsoleCategoriesPage({
  onCatalogChanged,
}: {
  onCatalogChanged: CatalogChanged
}) {
  const { t } = useTranslation("console")
  useDocumentTitle(t("documentTitle.categories"))

  const [search, setSearch] = useState("")
  const [form, setForm] = useState<{
    open: boolean
    category: ProductCategory | null
  }>({ open: false, category: null })
  const [deleteTarget, setDeleteTarget] = useState<ProductCategory | null>(
    null,
  )

  const deferredSearch = useDeferredValue(search)
  const categoriesQuery = useProductCategories()
  const deleteCategoryMutation = useDeleteProductCategory(onCatalogChanged)
  const categories = categoriesQuery.data ?? EMPTY_CATEGORIES
  const normalizedSearch = deferredSearch.trim().toLocaleLowerCase()
  const filteredCategories = useMemo(
    () =>
      normalizedSearch
        ? categories.filter((category) =>
            category.name.toLocaleLowerCase().includes(normalizedSearch),
          )
        : categories,
    [categories, normalizedSearch],
  )

  function openCreateDialog() {
    setForm({ open: true, category: null })
  }

  function openEditDialog(category: ProductCategory) {
    setForm({ open: true, category })
  }

  function confirmDelete() {
    if (!deleteTarget) {
      return
    }
    deleteCategoryMutation.mutate(deleteTarget.id, {
      onSettled: () => setDeleteTarget(null),
    })
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t("categories.title")}
        actions={
          <Button onClick={openCreateDialog}>
            <Plus aria-hidden />
            {t("categories.new")}
          </Button>
        }
      />

      {categoriesQuery.error && !categoriesQuery.data ? (
        <QueryError
          title={t("common.loadError")}
          description={describeConsoleError(categoriesQuery.error, t)}
          retryLabel={t("common.retry")}
          onRetry={categoriesQuery.refetch}
        />
      ) : (
        <Card className="gap-0 overflow-hidden p-0">
          <div className="flex flex-col gap-2 border-b p-4 sm:flex-row sm:items-center">
            <SearchInput
              containerClassName="sm:max-w-xs"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder={t("categories.searchPlaceholder")}
              aria-label={t("categories.searchPlaceholder")}
            />
            <p className="text-sm text-muted-foreground sm:ml-auto">
              {t("categories.count", { count: filteredCategories.length })}
            </p>
          </div>

          {categoriesQuery.error ? (
            <div className="px-4 pt-4">
              <QueryError
                title={t("common.loadError")}
                description={describeConsoleError(categoriesQuery.error, t)}
                retryLabel={t("common.retry")}
                onRetry={categoriesQuery.refetch}
              />
            </div>
          ) : null}

          {deleteCategoryMutation.error ? (
            <div className="px-4 pt-4">
              <Alert variant="destructive">
                <AlertCircle aria-hidden />
                <AlertTitle>{t("common.actionError")}</AlertTitle>
                <AlertDescription>
                  {describeConsoleError(deleteCategoryMutation.error, t)}
                </AlertDescription>
              </Alert>
            </div>
          ) : null}

          <CategoriesTable
            categories={filteredCategories}
            isPending={categoriesQuery.isPending}
            isCatalogEmpty={
              normalizedSearch === "" && categories.length === 0
            }
            onEdit={openEditDialog}
            onDelete={setDeleteTarget}
          />
        </Card>
      )}

      <CategoryFormDialog
        onCatalogChanged={onCatalogChanged}
        open={form.open}
        onOpenChange={(open) =>
          setForm((current) => ({ ...current, open }))
        }
        category={form.category ?? undefined}
      />

      <ConfirmDialog
        open={deleteTarget !== null}
        title={t("categories.deleteDialog.title")}
        description={t("categories.deleteDialog.description", {
          name: deleteTarget?.name ?? "",
          count: deleteTarget?.product_count ?? 0,
        })}
        cancelLabel={t("common.cancel")}
        confirmLabel={t("categories.deleteDialog.confirm")}
        confirmVariant="destructive"
        isPending={deleteCategoryMutation.isPending}
        onClose={() => setDeleteTarget(null)}
        onConfirm={confirmDelete}
      />
    </div>
  )
}
