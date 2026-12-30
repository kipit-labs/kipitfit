import { ChevronDown, Minus, Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kipit-labs/kipitidy/collapsible";
import { Input } from "@kipit-labs/kipitidy/input";
import { Toggle } from "@kipit-labs/kipitidy/toggle";

import { useMe } from "@/lib/auth";
import { perSide, ramp, usePlates } from "@/lib/plates";
import { formatWeight, parseWeight } from "@/lib/units";

import { Barbell } from "./Barbell";
import { PlatesFields } from "./PlatesSetting";

/** The bar loaded for a weight; the warm-up sets up to it, each shown on the bar when tapped. */
export function PlateCalculator({ initialG }: { initialG?: number | null }) {
  const { t } = useTranslation();
  const { unit } = useMe();
  const plates = usePlates();
  const [text, setText] = useState(formatWeight(initialG ?? plates.barG, unit, true));
  const [warmup, setWarmup] = useState<number>();
  const target = parseWeight(text, unit) ?? 0;
  const sets = ramp(target, plates);
  const shown = sets.find((s) => s.weightG === warmup)?.weightG ?? target;
  const side = perSide(shown, plates);
  // The smallest change the bar can take: the smallest plate on both sides.
  const stepG = 2 * Math.min(...plates.platesG);
  const change = (value: string) => {
    setText(value);
    setWarmup(undefined);
  };
  const by = (g: number) => change(formatWeight(Math.max(plates.barG, target + g), unit, true));
  const weight = (g: number) => `${formatWeight(g, unit)} ${unit}`;
  return (
    <div className="space-y-6">
      <div className="flex items-center justify-center gap-3">
        <Button variant="secondary" size="icon-lg" className="rounded-full" aria-label={t("plates.lighter", { weight: weight(stepG) })} disabled={target <= plates.barG} onClick={() => by(-stepG)}>
          <Minus />
        </Button>
        <div className="flex items-baseline gap-1.5">
          <Input
            aria-label={t("plates.target", { unit })}
            inputMode="decimal"
            autoComplete="off"
            className="h-14 w-32 text-center font-heading text-4xl font-semibold tabular-nums md:text-4xl"
            value={text}
            onChange={(e) => change(e.target.value)}
          />
          <span className="text-muted-foreground">{unit}</span>
        </div>
        <Button variant="secondary" size="icon-lg" className="rounded-full" aria-label={t("plates.heavier", { weight: weight(stepG) })} onClick={() => by(stepG)}>
          <Plus />
        </Button>
      </div>

      <div className="space-y-3">
        <Barbell plates={side?.plates ?? []} unit={unit} label={t("plates.perSide")} />
        <p className="text-center text-sm text-muted-foreground" aria-live="polite">
          {!side
            ? t("plates.underBar", { bar: weight(plates.barG) })
            : side.plates.length
              ? t("plates.side", { total: weight(shown), side: weight(side.plates.reduce((a, b) => a + b, 0)), bar: weight(plates.barG) })
              : t("plates.barOnly", { bar: weight(plates.barG) })}
        </p>
        {side && side.leftG > 0 && <p className="text-center text-sm text-destructive">{t("plates.left", { left: weight(side.leftG) })}</p>}
      </div>

      {sets.length > 0 && (
        <div className="space-y-2">
          <h3 className="text-sm font-medium">{t("plates.warmup")}</h3>
          <ol className="grid grid-cols-4 gap-2" aria-label={t("plates.warmup")}>
            {sets.map((s) => (
              <li key={s.weightG}>
                <Toggle
                  variant="outline"
                  className="h-14 w-full flex-col gap-0 tabular-nums"
                  pressed={shown === s.weightG}
                  onPressedChange={(on) => setWarmup(on ? s.weightG : undefined)}
                >
                  <span className="text-base font-semibold">{formatWeight(s.weightG, unit)}</span> <span className="text-xs opacity-70">× {s.reps}</span>
                </Toggle>
              </li>
            ))}
          </ol>
        </div>
      )}

      <Collapsible>
        <CollapsibleTrigger asChild>
          <Button variant="ghost" className="group -mx-2.5 w-[calc(100%+1.25rem)] justify-between text-muted-foreground">
            {t("plates.mine")}
            <ChevronDown className="transition-transform group-data-[state=open]:rotate-180" />
          </Button>
        </CollapsibleTrigger>
        <CollapsibleContent className="space-y-4">
          <PlatesFields />
        </CollapsibleContent>
      </Collapsible>
    </div>
  );
}
