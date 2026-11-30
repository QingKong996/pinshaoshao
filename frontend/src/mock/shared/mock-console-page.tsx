import type { ReactNode } from "react"
import type { LucideIcon } from "lucide-react"
import { Badge } from "@/shared/ui/badge"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/shared/ui/card"
import { PageHeader } from "@/shared/ui/page-header"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"

export type MockWorkflowStep = {
  icon: LucideIcon
  title: string
  description: string
}

export function MockConsolePage({
  documentTitle,
  title,
  description,
  primary,
  lookup,
  guideTitle,
  guideSteps,
  isolationIcon: IsolationIcon,
  isolationNote,
}: {
  documentTitle: string
  title: string
  description: string
  primary: ReactNode
  lookup: ReactNode
  guideTitle: string
  guideSteps: MockWorkflowStep[]
  isolationIcon: LucideIcon
  isolationNote: string
}) {
  useDocumentTitle(documentTitle)

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={title}
        description={description}
        actions={
          <Badge variant="secondary" className="font-mono">
            API v1
          </Badge>
        }
      />

      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1.45fr)_minmax(18rem,0.55fr)]">
        {primary}
        <div className="flex flex-col gap-6">
          {lookup}
          <Card>
            <CardHeader>
              <CardTitle>{guideTitle}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-5">
              <ol className="grid gap-4">
                {guideSteps.map((step, index) => {
                  const Icon = step.icon
                  return (
                    <li key={step.title} className="flex gap-3">
                      <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                        <Icon className="size-4" aria-hidden />
                      </span>
                      <div className="space-y-1">
                        <p className="text-sm font-medium">
                          {index + 1}. {step.title}
                        </p>
                        <p className="text-sm leading-relaxed text-muted-foreground">
                          {step.description}
                        </p>
                      </div>
                    </li>
                  )
                })}
              </ol>
              <div className="flex gap-2 rounded-lg border border-dashed p-3 text-xs leading-relaxed text-muted-foreground">
                <IsolationIcon className="mt-0.5 size-3.5 shrink-0" aria-hidden />
                <p>{isolationNote}</p>
              </div>
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  )
}
