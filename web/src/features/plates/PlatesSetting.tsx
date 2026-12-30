import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { useSetMe } from "@kipit-labs/accounts";
import { Section } from "@kipit-labs/kipitidy/section";
import { Toggle } from "@kipit-labs/kipitidy/toggle";

import { api, type Plates } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { plateSizes, usePlates } from "@/lib/plates";
import { formatWeight, parseWeight } from "@/lib/units";

/** The bar and plates you own, the only ones the calculator loads. */
export function PlatesSetting() {
  const { t } = useTranslation();
  return (
    <Section title={t("plates.mine")} description={t("plates.mineDescription")}>
      <PlatesFields />
    </Section>
  );
}

/** The same fields in the calculator, for a gym that has others. */
export function PlatesFields() {
  const { t } = useTranslation();
  const { unit } = useMe();
  const plates = usePlates();
  const setMe = useSetMe();
  const [bar, setBar] = useState(formatWeight(plates.barG, unit, true));
  const save = useMutation({
    meta: { error: t("me.saveFailed") },
    mutationFn: (p: Plates) => api.updateMe({ plates: p }),
    onSuccess: setMe,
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
    <>
      <FloatingInput
        label={`${t("plates.barWeight")} (${unit})`}
        inputMode="decimal"
        value={bar}
        onChange={(e) => setBar(e.target.value)}
        onBlur={saveBar}
        onKeyDown={(e) => e.key === "Enter" && saveBar()}
      />
      <div className="flex flex-wrap gap-2" role="group" aria-label={t("plates.sizes")}>
        {plateSizes[unit].map((g) => (
          <Toggle key={g} variant="outline" className="min-w-12 tabular-nums" pressed={plates.platesG.includes(g)} onPressedChange={() => toggle(g)}>
            {formatWeight(g, unit)}
          </Toggle>
        ))}
      </div>
    </>
  );
}
