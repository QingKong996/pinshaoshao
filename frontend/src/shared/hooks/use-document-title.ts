import { useEffect } from "react"

export function useDocumentTitle(title?: string) {
  useEffect(() => {
    if (title !== undefined) {
      document.title = title
    }
  }, [title])
}
