import { ChevronRight } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { ResponsiveSheet, ResponsiveSheetContent, ResponsiveSheetDescription, ResponsiveSheetHeader, ResponsiveSheetTitle } from "@kipit-labs/kipitidy/responsive-sheet";

import { useMe } from "@/lib/auth";
import { perSide, usePlates } from "@/lib/plates";
import { formatWeight } from "@/lib/units";

import { Barbell } from "./Barbell";
import { PlateCalculator } from "./PlateCalculator";

/** What to load for a barbell exercise's next set, drawn; a tap opens the plate calculator on it. */
export function PlateLine({ name, weightG }: { name: string; weightG?: number | null }) {
  const { t } = useTranslation();
  const { unit } = useMe();
  const plates = usePlates();
  const [open, setOpen] = useState(false);
  const side = weightG ? perSide(weightG, plates) : undefined;
  const weight = (g: number) => `${formatWeight(g, unit)} ${unit}`;
  return (
    <>
      <Button variant="ghost" className="mt-2 -ml-1 w-full justify-start gap-3 px-1 font-normal" aria-label={t("plates.open", { name })} onClick={() => setOpen(true)}>
        <Barbell small plates={side?.plates ?? []} unit={unit} />
        <span className="min-w-0 flex-1 truncate text-left text-muted-foreground tabular-nums">
          {side?.leftG
            ? t("plates.short", { left: weight(side.leftG) })
            : side?.plates.length
              ? t("plates.eachSide", { plates: side.plates.map((g) => formatWeight(g, unit)).join(" + ") })
              : side
                ? t("plates.barOnly", { bar: weight(plates.barG) })
                : t("plates.title")}
        </span>
        <ChevronRight className="text-muted-foreground" />
      </Button>
      <ResponsiveSheet open={open} onOpenChange={setOpen}>
        <ResponsiveSheetContent>
          <ResponsiveSheetHeader>
            <ResponsiveSheetTitle>{t("plates.title")}</ResponsiveSheetTitle>
            <ResponsiveSheetDescription>{name}</ResponsiveSheetDescription>
          </ResponsiveSheetHeader>
          {/* Mounted per opening, so it starts from the set's weight. */}
          <div className="px-4 pb-4">{open && <PlateCalculator initialG={weightG} />}</div>
        </ResponsiveSheetContent>
      </ResponsiveSheet>
    </>
  );
}
