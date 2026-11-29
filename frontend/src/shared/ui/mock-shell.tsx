import type { ReactNode } from "react"
import { LogOut } from "lucide-react"
import { Link } from "react-router"
import { Badge } from "@/shared/ui/badge"
import { BrandMark } from "@/shared/ui/brand-mark"
import { Button } from "@/shared/ui/button"
import { LanguageSwitcher } from "@/shared/ui/language-switcher"

export function MockShell({
  homePath,
  title,
  subtitle,
  sandbox,
  footer,
  signedIn,
  signOut,
  signOutLabel,
  children,
}: {
  homePath: string
  title: string
  subtitle: string
  sandbox: string
  footer: string
  signedIn: boolean
  signOut: () => void
  signOutLabel: string
  children: ReactNode
}) {
  return (
    <div className="flex min-h-svh flex-col bg-muted/20">
      <header className="border-b border-border/70 bg-background/90 backdrop-blur-xl">
        <div className="mx-auto flex h-16 w-full max-w-6xl items-center gap-3 px-4 sm:px-6">
          <BrandMark />
          <span
            className="hidden h-6 w-px bg-border sm:block"
            aria-hidden
          />
          <Link
            to={homePath}
            className="flex min-w-0 flex-col rounded-md outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
          >
            <span className="truncate text-sm font-semibold tracking-tight">
              {title}
            </span>
            <span className="hidden truncate text-[10px] font-medium tracking-[0.16em] text-muted-foreground uppercase sm:block">
              {subtitle}
            </span>
          </Link>
          <div className="ml-auto flex items-center gap-2">
            <Badge variant="outline" className="hidden sm:inline-flex">
              {sandbox}
            </Badge>
            <LanguageSwitcher />
            {signedIn ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={signOut}
              >
                <LogOut aria-hidden />
                <span className="hidden sm:inline">{signOutLabel}</span>
              </Button>
            ) : null}
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-8 sm:px-6 sm:py-12">
        {children}
      </main>

      <footer className="border-t border-border/70 bg-background/60">
        <div className="mx-auto w-full max-w-6xl px-4 py-5 text-xs text-muted-foreground sm:px-6">
          {footer}
        </div>
      </footer>
    </div>
  )
}
