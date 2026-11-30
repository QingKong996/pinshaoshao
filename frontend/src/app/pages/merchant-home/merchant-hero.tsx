import { ArrowRight, Check, Store } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Link } from "react-router"
import { Badge } from "@/shared/ui/badge"
import { buttonVariants } from "@/shared/ui/button-variants"
import { MerchantConsolePreview } from "./merchant-console-preview"
import { TRUST_POINTS } from "./merchant-home-content"

export function MerchantHero() {
  const { t } = useTranslation()

  return (
    <section className="relative isolate overflow-hidden">
      <div aria-hidden className="pointer-events-none absolute inset-0 -z-10">
        <div className="absolute -top-48 left-1/2 h-hero-glow w-hero-glow -translate-x-1/2 rounded-full bg-hero-glow" />
        <div className="absolute inset-0 bg-grid-hero opacity-45" />
      </div>

      <div className="mx-auto grid w-full max-w-6xl gap-14 px-4 py-16 sm:px-6 sm:py-20 lg:layout-hero lg:items-center lg:gap-16 lg:py-28">
        <div className="max-w-2xl">
          <Badge
            variant="brand"
            className="h-7 gap-1.5 px-3"
          >
            <Store aria-hidden />
            {t("home:merchant.hero.badge")}
          </Badge>

          <h1 className="mt-6 font-heading text-4xl font-semibold tracking-display text-balance sm:text-5xl lg:text-display">
            {t("home:merchant.hero.title.lead")}
            <span className="mt-1 block bg-gradient-to-r from-brand via-brand-accent to-brand-accent-strong bg-clip-text text-transparent">
              {t("home:merchant.hero.title.highlight")}
            </span>
          </h1>

          <p className="mt-6 max-w-xl text-base leading-7 text-muted-foreground sm:text-lg sm:leading-8">
            {t("home:merchant.hero.description")}
          </p>

          <div className="mt-8 flex flex-col gap-3 sm:flex-row">
            <Link
              to="/merchant/signup"
              className={buttonVariants({
                size: "lg",
                className: "h-11 rounded-xl px-5",
              })}
            >
              {t("home:merchant.hero.actions.signUp")}
              <ArrowRight aria-hidden />
            </Link>
            <Link
              to="/merchant/signin"
              className={buttonVariants({
                variant: "outline",
                size: "lg",
                className: "h-11 rounded-xl px-5",
              })}
            >
              {t("home:merchant.hero.actions.signIn")}
            </Link>
          </div>

          <ul className="mt-8 flex flex-wrap gap-x-5 gap-y-3">
            {TRUST_POINTS.map((key) => (
              <li
                key={key}
                className="flex items-center gap-2 text-sm text-muted-foreground"
              >
                <span className="grid size-5 place-items-center rounded-full bg-success/10 text-success">
                  <Check className="size-3" aria-hidden />
                </span>
                {t(key)}
              </li>
            ))}
          </ul>
        </div>

        <MerchantConsolePreview />
      </div>
    </section>
  )
}
