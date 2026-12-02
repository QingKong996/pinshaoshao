import { AlertDialog } from "@base-ui/react/alert-dialog"
import { LoaderCircle } from "lucide-react"
import { Alert, AlertDescription } from "@/shared/ui/alert"
import { Button } from "@/shared/ui/button"

export type ConfirmDialogProps = {
  open: boolean
  title: string
  description: string
  confirmLabel: string
  cancelLabel: string
  confirmVariant?: "default" | "destructive"
  isPending?: boolean
  errorMessage?: string | null
  onClose: () => void
  onConfirm: () => void
}

export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel,
  cancelLabel,
  confirmVariant = "default",
  isPending = false,
  errorMessage,
  onClose,
  onConfirm,
}: ConfirmDialogProps) {
  return (
    <AlertDialog.Root
      data-slot="alert-dialog"
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen && !isPending) {
          onClose()
        }
      }}
    >
      <AlertDialog.Portal data-slot="alert-dialog-portal">
        <AlertDialog.Backdrop
          data-slot="alert-dialog-overlay"
          className="fixed inset-0 isolate z-50 bg-black/10 duration-100 supports-backdrop-filter:backdrop-blur-xs data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0"
        />
        <AlertDialog.Popup
          data-slot="alert-dialog-content"
          data-size="default"
          className="fixed top-1/2 left-1/2 z-50 grid w-full max-w-xs -translate-x-1/2 -translate-y-1/2 gap-4 rounded-xl bg-popover p-4 text-popover-foreground ring-1 ring-foreground/10 duration-100 outline-none sm:max-w-sm data-open:animate-in data-open:fade-in-0 data-open:zoom-in-95 data-closed:animate-out data-closed:fade-out-0 data-closed:zoom-out-95"
        >
          <div data-slot="alert-dialog-header" className="grid grid-rows-[auto_1fr] place-items-center gap-1.5 text-center sm:place-items-start sm:text-left">
            <AlertDialog.Title data-slot="alert-dialog-title" className="font-heading text-base font-medium">
              {title}
            </AlertDialog.Title>
            <AlertDialog.Description
              data-slot="alert-dialog-description"
              className="text-sm text-balance text-muted-foreground md:text-pretty *:[a]:underline *:[a]:underline-offset-3 *:[a]:hover:text-foreground"
            >
              {description}
            </AlertDialog.Description>
          </div>

          {errorMessage ? (
            <Alert variant="destructive">
              <AlertDescription>{errorMessage}</AlertDescription>
            </Alert>
          ) : null}

          <div data-slot="alert-dialog-footer" className="-mx-4 -mb-4 flex flex-col-reverse gap-2 rounded-b-xl border-t bg-muted/50 p-4 sm:flex-row sm:justify-end">
            <AlertDialog.Close data-slot="alert-dialog-cancel" render={<Button variant="outline" />} disabled={isPending}>
              {cancelLabel}
            </AlertDialog.Close>
            <Button variant={confirmVariant} disabled={isPending} onClick={onConfirm}>
              {isPending && <LoaderCircle className="animate-spin" aria-hidden />}
              {confirmLabel}
            </Button>
          </div>
        </AlertDialog.Popup>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
