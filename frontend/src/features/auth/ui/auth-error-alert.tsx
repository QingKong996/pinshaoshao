import { CircleAlert } from "lucide-react"
import { Alert, AlertDescription } from "@/shared/ui/alert"

type AuthErrorAlertProps = {
  message: string
}

export function AuthErrorAlert({ message }: AuthErrorAlertProps) {
  return (
    <Alert variant="destructive">
      <CircleAlert className="size-4 shrink-0" aria-hidden />
      <AlertDescription>{message}</AlertDescription>
    </Alert>
  )
}
