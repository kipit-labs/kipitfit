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
      {/* A grid of cards from lg. */}
      <div className="space-y-4 lg:grid lg:grid-cols-2 lg:items-start lg:gap-4 lg:space-y-0">
        <Tools />
        <PlatesSetting />
      </div>
    </>
  );
}
