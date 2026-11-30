export const ALL_STATUS_FILTER = "all"

export type StatusFilterValue<TStatus extends string> =
  | typeof ALL_STATUS_FILTER
  | TStatus

export type StatusListQuery<TStatus extends string> = {
  page: number
  page_size: number
  status?: TStatus
}

export function buildStatusListQuery<TStatus extends string>({
  page,
  pageSize,
  statusFilter,
}: {
  page: number
  pageSize: number
  statusFilter: StatusFilterValue<TStatus>
}): StatusListQuery<TStatus> {
  const query: StatusListQuery<TStatus> = {
    page,
    page_size: pageSize,
  }
  if (statusFilter !== ALL_STATUS_FILTER) {
    query.status = statusFilter
  }
  return query
}
