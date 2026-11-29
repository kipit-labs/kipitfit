import { useTranslation } from "react-i18next";

import { Back } from "@/features/history/History";
import { PageTitle } from "@/features/layout/Layout";
import { PlatesSetting } from "@/features/tools/PlatesSetting";
import { Tools } from "@/features/tools/Calculators";

export function ToolsPage() {
  const { t } = useTranslation();
  return (
    <>
      <Back to="/workout" label={t("nav.workout")} />
      <PageTitle>{t("tools.title")}</PageTitle>
      <div className="space-y-4">
        <Tools />
        <PlatesSetting />
      </div>
    </>
  );
}
