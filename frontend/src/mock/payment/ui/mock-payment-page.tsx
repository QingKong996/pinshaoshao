import { ArrowRight, Ban, CreditCard, Webhook } from "lucide-react"
import { useTranslation } from "react-i18next"
import { MockConsolePage } from "@/mock/shared/mock-console-page"
import { MockLookupCard } from "@/mock/shared/mock-lookup-card"
import { mockPaymentDetailPath } from "../model/paths"
import { CreatePaymentCard } from "./create-payment-card"

export function MockPaymentPage() {
  const { t } = useTranslation("mockpayment")

  return (
    <MockConsolePage
      documentTitle={t("documentTitle.console")}
      title={t("console.title")}
      description={t("console.description")}
      primary={<CreatePaymentCard />}
      lookup={
        <MockLookupCard
          inputId="mockpay-payment-no"
          title={t("console.lookup.title")}
          description={t("console.lookup.description")}
          label={t("console.lookup.label")}
          placeholder={t("console.lookup.placeholder")}
          requiredMessage={t("console.lookup.required")}
          submitLabel={t("console.lookup.submit")}
          buildDetailPath={mockPaymentDetailPath}
        />
      }
      guideTitle={t("console.guide.title")}
      guideSteps={[
        {
          icon: CreditCard,
          title: t("console.guide.create.title"),
          description: t("console.guide.create.description"),
        },
        {
          icon: ArrowRight,
          title: t("console.guide.pay.title"),
          description: t("console.guide.pay.description"),
        },
        {
          icon: Webhook,
          title: t("console.guide.notify.title"),
          description: t("console.guide.notify.description"),
        },
      ]}
      isolationIcon={Ban}
      isolationNote={t("console.guide.isolation")}
    />
  )
}
