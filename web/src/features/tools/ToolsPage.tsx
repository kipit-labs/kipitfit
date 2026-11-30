import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";

import { PlatesSetting } from "@/features/tools/PlatesSetting";
import { Tools } from "@/features/tools/Calculators";

export function ToolsPage() {
  const { t } = useTranslation();
  return (
    <>
      <PageHeader
        title={t("tools.title")}
        // From md the sidebar has the way back.
        back={
          <Link to="/workout" className="md:hidden">
            {t("nav.workout")}
          </Link>
        }
        className="mb-6"
      />
      <div className="space-y-4">
        <Tools />
        <PlatesSetting />
      </div>
    </>
  );
}
