import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Section } from "@kipit-labs/kipitidy/section";
import { cn } from "cn";

import { api, type AuthState, type Plates } from "@/lib/api";
import { authQuery, useMe } from "@/lib/auth";
import { plateSizes, usePlates } from "@/lib/plates";
import { formatWeight, parseWeight } from "@/lib/units";

/** Which bar and plates the calculator may use. */
export function PlatesSetting() {
  const { t } = useTranslation();
  const { unit } = useMe();
  const plates = usePlates();
  const qc = useQueryClient();
  const [bar, setBar] = useState(formatWeight(plates.barG, unit, true));
  const save = useMutation({
    meta: { error: t("me.saveFailed") },
    mutationFn: (p: Plates) => api.updateMe({ plates: p }),
    onSuccess: (user) => qc.setQueryData(authQuery.queryKey, (old?: AuthState) => ({ registrationOpen: false, ...old, setupRequired: false, user })),
  });
  const saveBar = () => {
    const barG = parseWeight(bar, unit);
    if (barG != null && barG !== plates.barG) save.mutate({ ...plates, barG });
  };
  const toggle = (g: number) => {
    const has = plates.platesG.includes(g);
    if (has && plates.platesG.length === 1) return; // keep at least one size
    save.mutate({ ...plates, platesG: has ? plates.platesG.filter((p) => p !== g) : [...plates.platesG, g] });
  };
  return (
    <Section title={t("tools.myPlates")} description={t("tools.myPlatesDescription")}>
      <FloatingInput
        label={`${t("tools.barWeight")} (${unit})`}
        inputMode="decimal"
        value={bar}
        onChange={(e) => setBar(e.target.value)}
        onBlur={saveBar}
        onKeyDown={(e) => e.key === "Enter" && saveBar()}
      />
      <div className="flex flex-wrap gap-1.5" role="group" aria-label={t("tools.sizes")}>
        {plateSizes[unit].map((g) => {
          const on = plates.platesG.includes(g);
          return (
            <Button key={g} size="sm" variant="outline" aria-pressed={on} className={cn("tabular-nums", on && "border-primary bg-primary/15")} onClick={() => toggle(g)}>
              {formatWeight(g, unit)}
            </Button>
          );
        })}
      </div>
    </Section>
  );
}
