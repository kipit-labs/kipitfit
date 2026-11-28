import { useTranslation } from "react-i18next";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";

import { visibilities, type Visibility } from "@/lib/api";

/** Who sees the profile's workouts, or one workout: only me, friends, everyone; with what the choice means. */
export function VisibilityPicker({
  legend,
  value,
  onChange,
  of,
}: {
  legend: string;
  value: Visibility;
  onChange: (v: Visibility) => void;
  /** Whose visibility: the profile's (all workouts) or one workout's, for the hint's wording. */
  of: "profile" | "workout";
}) {
  const { t } = useTranslation();
  return (
    <fieldset className="space-y-2">
      <legend className="mb-2 text-sm font-medium">{legend}</legend>
      <Segmented value={value} onValueChange={(v) => v && onChange(v as Visibility)} className="w-full">
        {visibilities.map((v) => (
          <SegmentedItem key={v} value={v} className="flex-1">
            {t(`visibility.${v}`)}
          </SegmentedItem>
        ))}
      </Segmented>
      <p className="text-sm text-muted-foreground">{t(`visibility.${of}_${value}`)}</p>
    </fieldset>
  );
}
