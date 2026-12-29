import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";

import { useMe } from "@/lib/auth";
import { usePlates } from "@/lib/plates";
import { weightSign } from "@/lib/sets";
import { isWorking } from "@/lib/suggest";
import { formatWeight } from "@/lib/units";
import { suggestionOf, type Live } from "./model";
import { dispatch } from "./store";

/** The next weight for exercise i and why, with a button that writes it in the sets left; nothing until it's tapped. */
export function SuggestionLine({ live, i }: { live: Live; i: number }) {
  const { t } = useTranslation();
  const { unit, suggestOff } = useMe();
  const s = suggestionOf(live, i, unit, usePlates());
  if (suggestOff || !s) return null;
  const e = live.exercises[i];
  const text = (g: number) => (g ? `${weightSign(e.exercise.kind)}${formatWeight(g, unit)} ${unit}` : t("suggest.bodyweight"));
  const weight = text(s.weightG);
  return (
    <div className="mt-2 flex items-center gap-2 rounded-md bg-muted/50 py-1.5 pr-1.5 pl-2.5 text-sm">
      <p className="min-w-0 flex-1">
        <span className="font-medium">{t(s.weightG === s.fromG ? "suggest.stay" : "suggest.try", { weight })}</span>{" "}
        <span className="text-muted-foreground">
          {t(s.reps == null ? `suggest.${s.why}Range` : `suggest.${s.why}`, { reps: s.reps, weight: text(s.fromG) })}
        </span>
      </p>
      <Button
        size="sm"
        variant="outline"
        aria-label={t("suggest.useWeight", { weight })}
        disabled={!e.sets.some((x) => isWorking(x) && !x.done)}
        onClick={() => dispatch({ type: "useWeight", i, weightG: s.weightG, lighter: s.lighter })}
      >
        {t("suggest.use")}
      </Button>
    </div>
  );
}
