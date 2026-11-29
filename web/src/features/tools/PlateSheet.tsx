import { useTranslation } from "react-i18next";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@kipit-labs/kipitidy/sheet";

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
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent side="bottom" className="max-h-[85svh] overflow-y-auto rounded-t-2xl">
        <SheetHeader>
          <SheetTitle>{t("tools.plates")}</SheetTitle>
          <SheetDescription>{name}</SheetDescription>
        </SheetHeader>
        {/* Mounted per opening, so it starts from the set's weight. */}
        <div className="px-4 pb-[max(1rem,env(safe-area-inset-bottom))]">{open && <PlateCalculator initialG={weightG} />}</div>
      </SheetContent>
    </Sheet>
  );
}
