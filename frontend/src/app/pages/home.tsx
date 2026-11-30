import { useTranslation } from "react-i18next"
import { useAuth } from "@/features/auth"
import { FeedPage, FeedSignedOut } from "@/features/feed"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"

export default function HomePage() {
  const { t } = useTranslation()
  const { session } = useAuth()
  useDocumentTitle(t("home:documentTitle"))

  return session ? <FeedPage /> : <FeedSignedOut />
}
