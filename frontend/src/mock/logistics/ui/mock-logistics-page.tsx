import { ArrowRight, PackageCheck, Store, Webhook } from "lucide-react"
import { useTranslation } from "react-i18next"
import { MockConsolePage } from "@/mock/shared/mock-console-page"
import { MockLookupCard } from "@/mock/shared/mock-lookup-card"
import { mockLogisticsDetailPath } from "../model/paths"
import { CreateShipmentCard } from "./create-shipment-card"

export function MockLogisticsPage() {
  const { t } = useTranslation("mocklogistics")

  return (
    <MockConsolePage
      documentTitle={t("documentTitle.console")}
      title={t("console.title")}
      description={t("console.description")}
      primary={<CreateShipmentCard />}
      lookup={
        <MockLookupCard
          inputId="mocklogistics-shipment-no"
          title={t("console.lookup.title")}
          description={t("console.lookup.description")}
          label={t("console.lookup.label")}
          placeholder={t("console.lookup.placeholder")}
          requiredMessage={t("console.lookup.required")}
          submitLabel={t("console.lookup.submit")}
          buildDetailPath={mockLogisticsDetailPath}
        />
      }
      guideTitle={t("console.guide.title")}
      guideSteps={[
        {
          icon: PackageCheck,
          title: t("console.guide.create.title"),
          description: t("console.guide.create.description"),
        },
        {
          icon: Store,
          title: t("console.guide.pickup.title"),
          description: t("console.guide.pickup.description"),
        },
        {
          icon: Webhook,
          title: t("console.guide.advance.title"),
          description: t("console.guide.advance.description"),
        },
      ]}
      isolationIcon={ArrowRight}
      isolationNote={t("console.guide.isolation")}
    />
  )
}
