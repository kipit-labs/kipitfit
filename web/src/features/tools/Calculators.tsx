import { useState } from "react";
import { useTranslation } from "react-i18next";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Section } from "@kipit-labs/kipitidy/section";

import type { Unit } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { perSide, ramp, repMaxes, usePlates } from "@/lib/plates";
import { formatWeight, parseWeight } from "@/lib/units";

const kgText = (g: number, unit: Unit) => `${formatWeight(g, unit)} ${unit}`;

function WeightField({ label, value, onChange, unit }: { label: string; value: string; onChange: (v: string) => void; unit: Unit }) {
  return <FloatingInput label={`${label} (${unit})`} inputMode="decimal" value={value} onChange={(e) => onChange(e.target.value)} />;
}

/** Plates a side for a target weight, then the warm-up sets up to it. */
export function PlateCalculator({ initialG }: { initialG?: number | null }) {
  const { t } = useTranslation();
  const { unit } = useMe();
  const plates = usePlates();
  const [text, setText] = useState(initialG ? formatWeight(initialG, unit, true) : "");
  const target = parseWeight(text, unit);
  const side = target ? perSide(target, plates) : undefined;
  const sets = target ? ramp(target, plates) : [];
  return (
    <div className="space-y-4">
      <WeightField label={t("tools.target")} value={text} onChange={setText} unit={unit} />
      {target != null && target > 0 && !side && <p className="text-sm text-muted-foreground">{t("tools.underBar", { bar: kgText(plates.barG, unit) })}</p>}
      {side && (
        <div className="space-y-2 text-sm">
          <p className="text-muted-foreground">{t("tools.bar", { bar: kgText(plates.barG, unit) })}</p>
          {side.plates.length > 0 && (
            <ul className="flex flex-wrap gap-1.5" aria-label={t("tools.perSide")}>
              {side.plates.map((g, i) => (
                <li key={i} className="rounded-md bg-primary/15 px-2 py-1 font-medium tabular-nums">
                  {formatWeight(g, unit)}
                </li>
              ))}
            </ul>
          )}
          {side.leftG > 0 && <p className="text-destructive">{t("tools.left", { left: kgText(side.leftG, unit) })}</p>}
        </div>
      )}
      {sets.length > 0 && (
        <div>
          <h3 className="mb-1 text-sm font-medium">{t("tools.warmup")}</h3>
          <ol className="space-y-1 text-sm tabular-nums" aria-label={t("tools.warmup")}>
            {sets.map((s, i) => (
              <li key={i}>
                {kgText(s.weightG, unit)} × {s.reps}
              </li>
            ))}
          </ol>
        </div>
      )}
    </div>
  );
}

/** An estimated one-rep max from weight × reps, and what that says for 1 to 10 reps. */
export function OneRepMax() {
  const { t } = useTranslation();
  const { unit } = useMe();
  const [weight, setWeight] = useState("");
  const [reps, setReps] = useState("");
  const w = parseWeight(weight, unit);
  const table = w ? repMaxes(w, Number(reps)) : undefined;
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-2">
        <WeightField label={t("tools.weight")} value={weight} onChange={setWeight} unit={unit} />
        <FloatingInput label={t("tools.reps")} inputMode="numeric" value={reps} onChange={(e) => setReps(e.target.value)} />
      </div>
      {table && (
        <>
          <p className="text-sm">
            {t("tools.e1rm")} <span className="text-lg font-semibold tabular-nums">{kgText(table[0].weightG, unit)}</span>
          </p>
          <ol className="grid grid-cols-2 gap-x-4 gap-y-1 text-sm tabular-nums" aria-label={t("tools.repMaxes")}>
            {table.map((r) => (
              <li key={r.reps} className="flex justify-between">
                <span className="text-muted-foreground">{t("tools.repsCount", { count: r.reps })}</span>
                <span>{kgText(r.weightG, unit)}</span>
              </li>
            ))}
          </ol>
        </>
      )}
    </div>
  );
}

/** The calculators, from the Workout tab. */
export function Tools() {
  const { t } = useTranslation();
  return (
    // From lg its cards join the Tools page's grid.
    <div className="space-y-4 lg:contents">
      <Section title={t("tools.plates")}>
        <PlateCalculator />
      </Section>
      <Section title={t("tools.oneRepMax")}>
        <OneRepMax />
      </Section>
    </div>
  );
}
