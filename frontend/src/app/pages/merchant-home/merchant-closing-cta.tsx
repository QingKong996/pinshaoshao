import { ArrowRight, Check } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Link } from "react-router"
import { Badge } from "@/shared/ui/badge"
import { buttonVariants } from "@/shared/ui/button-variants"
import { ASSURANCES } from "./merchant-home-content"

export function MerchantClosingCta() {
  const { t } = useTranslation()

  return (
    <section className="mx-auto w-full max-w-6xl px-4 pb-20 sm:px-6 lg:pb-24">
      <div className="relative overflow-hidden rounded-3xl bg-inverse px-6 py-14 text-inverse-foreground sm:px-10 lg:px-14 lg:py-16">
        <div aria-hidden className="pointer-events-none absolute inset-0">
          <div className="absolute -top-28 -left-16 size-80 rounded-full bg-brand/20 blur-3xl" />
          <div className="absolute -right-16 bottom-0 size-72 rounded-full bg-brand-accent/15 blur-3xl" />
          <div className="absolute inset-0 bg-grid-inverse" />
        </div>

        <div className="relative max-w-2xl">
          <Badge
            variant="inverse"
          >
            {t("home:merchant.closingCta.badge")}
          </Badge>
          <h2 className="mt-5 font-heading text-3xl font-semibold tracking-tight text-balance sm:text-4xl">
            {t("home:merchant.closingCta.title.lead")}
            <span className="mt-1 block text-brand-inverse">
              {t("home:merchant.closingCta.title.highlight")}
            </span>
          </h2>
          <p className="mt-4 max-w-xl text-sm leading-7 text-white/70 sm:text-base">
            {t("home:merchant.closingCta.description")}
          </p>

          <div className="mt-7 flex flex-col gap-3 sm:flex-row">
            <Link
              to="/merchant/signup"
              className={buttonVariants({
                variant: "secondary",
                size: "lg",
                className: "h-11 rounded-xl bg-white px-5 hover:bg-white/90",
              })}
            >
              {t("home:merchant.closingCta.actions.signUp")}
              <ArrowRight aria-hidden />
            </Link>
            <Link
              to="/merchant/signin"
              className={buttonVariants({
                variant: "outline",
                size: "lg",
                className:
                  "h-11 rounded-xl border-white/15 bg-white/5 px-5 text-white hover:bg-white/10 hover:text-white",
              })}
            >
              {t("home:merchant.closingCta.actions.signIn")}
            </Link>
          </div>

          <ul className="mt-7 flex flex-wrap gap-x-5 gap-y-2.5">
            {ASSURANCES.map((key) => (
              <li
                key={key}
                className="flex items-center gap-2 text-xs text-white/65"
              >
                <Check className="size-3.5 text-brand-inverse" aria-hidden />
                {t(key)}
              </li>
            ))}
          </ul>
        </div>
      </div>
    </section>
  )
}
