import type { LucideIcon } from "lucide-react"
import { Link } from "react-router"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import { buttonVariants } from "@/shared/ui/button-variants"
import { Card } from "@/shared/ui/card"

export type SignedOutStateProps = {
  icon: LucideIcon
  title: string
  description: string
  actionLabel: string
  actionTo?: string
  documentTitle?: string
}

export function SignedOutState({
  icon: Icon,
  title,
  description,
  actionLabel,
  actionTo = "/signin",
  documentTitle,
}: SignedOutStateProps) {
  useDocumentTitle(documentTitle)

  return (
    <Card className="items-center gap-4 px-6 py-16 text-center">
      <div className="flex size-12 items-center justify-center rounded-full bg-muted">
        <Icon className="size-6 text-muted-foreground" aria-hidden />
      </div>
      <div className="space-y-1">
        <h1 className="font-heading text-2xl font-semibold text-balance">
          {title}
        </h1>
        <p className="max-w-md text-muted-foreground">{description}</p>
      </div>
      <Link to={actionTo} className={buttonVariants()}>
        {actionLabel}
      </Link>
    </Card>
  )
}
