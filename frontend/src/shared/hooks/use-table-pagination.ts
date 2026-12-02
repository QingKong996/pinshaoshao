import { useState } from "react"

export function useTablePagination() {
  const [page, onPageChange] = useState(1)
  const [pageSize, setPageSize] = useState(10)

  function onPageSizeChange(size: number) {
    setPageSize(size)
    onPageChange(1)
  }

  return { page, pageSize, onPageChange, onPageSizeChange }
}
