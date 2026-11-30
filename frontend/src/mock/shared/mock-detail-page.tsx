import type { ReactNode } from "react"
import { Link } from "react-router"
import { buttonVariants } from "@/shared/ui/button-variants"
import { QueryError } from "@/shared/ui/query-error"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"

export function MockDetailPage<T>({
  id,
  documentTitle,
  backPath,
  backLabel,
  notFoundTitle,
  invalidDescription,
  loadErrorTitle,
  retryLabel,
  query,
  describeError,
  skeleton,
  renderDetail,
}: {
  id: string
  documentTitle: string
  backPath: string
  backLabel: string
  notFoundTitle: string
  invalidDescription: string
  loadErrorTitle: string
  retryLabel: string
  query: {
    data: T | undefined
    error: unknown
    isPending: boolean
    isFetching: boolean
    refetch: () => unknown
  }
  describeError: (error: unknown) => string
  skeleton: ReactNode
  renderDetail: (data: T, isRefreshing: boolean, onRefresh: () => void) => ReactNode
}) {
  useDocumentTitle(documentTitle)

  if (!id) {
    return (
      <QueryError
        title={notFoundTitle}
        description={invalidDescription}
        action={
          <Link
            to={backPath}
            className={buttonVariants({ variant: "outline", size: "sm" })}
          >
            {backLabel}
          </Link>
        }
      />
    )
  }

  if (query.error && !query.data) {
    return (
      <div className="space-y-4">
        <QueryError
          title={loadErrorTitle}
          description={describeError(query.error)}
          retryLabel={retryLabel}
          onRetry={() => void query.refetch()}
        />
        <Link
          to={backPath}
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          {backLabel}
        </Link>
      </div>
    )
  }

  if (query.isPending) {
    return <>{skeleton}</>
  }

  if (!query.data) {
    return null
  }

  return (
    <>
      {renderDetail(query.data, query.isFetching, () => void query.refetch())}
    </>
  )
}
