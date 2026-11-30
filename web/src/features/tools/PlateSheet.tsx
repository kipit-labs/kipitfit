import { useTranslation } from "react-i18next";
import { ResponsiveSheet, ResponsiveSheetContent, ResponsiveSheetDescription, ResponsiveSheetHeader, ResponsiveSheetTitle } from "@kipit-labs/kipitidy/responsive-sheet";

import { PlateCalculator } from "@/features/tools/Calculators";

/** The plate calculator over the live workout, for an exercise's next set. */
export function PlateSheet({
  open,
  onOpenChange,
  name,
  weightG,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  name: string;
  weightG?: number | null;
}) {
  const { t } = useTranslation();
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      <ResponsiveSheetContent>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("tools.plates")}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>{name}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {/* Mounted per opening, so it starts from the set's weight. */}
        <div className="px-4 pb-4">{open && <PlateCalculator initialG={weightG} />}</div>
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}
