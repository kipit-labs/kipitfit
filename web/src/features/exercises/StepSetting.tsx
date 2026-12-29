import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Section } from "@kipit-labs/kipitidy/section";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kipit-labs/kipitidy/select";

import { api, type ExerciseSummary, type Unit } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { usePlates } from "@/lib/plates";
import { fieldsOf } from "@/lib/sets";
import { recentQuery, usualStepG } from "@/lib/suggest";
import { formatWeight, gramsPerLb } from "@/lib/units";
import { loadRecent } from "@/features/live/store";

const steps: Record<Unit, number[]> = {
  kg: [500, 1000, 1250, 2000, 2500, 4000, 5000, 10000],
  lb: [1, 2.5, 5, 10, 15, 20].map((n) => Math.round(n * gramsPerLb)),
};

/** How much a suggested weight moves by for this exercise: what its dumbbells or its stack go up in. */
export function StepSetting({ exercise: e }: { exercise: ExerciseSummary }) {
  const { t } = useTranslation();
  const { unit } = useMe();
  const plates = usePlates();
  const qc = useQueryClient();
  const recent = useQuery(recentQuery);
  const save = useMutation({
    meta: { error: t("me.saveFailed") },
    mutationFn: (stepG: number | null) => api.setStep(e.id, stepG),
    // The workout under way takes it too.
    onSuccess: () => loadRecent(qc),
  });
  if (!fieldsOf(e.kind).weight || !recent.data) return null;
  const stepG = recent.data[e.id]?.stepG ?? null;
  // One set in the other unit shows as it is.
  const choices = stepG == null || steps[unit].includes(stepG) ? steps[unit] : [stepG, ...steps[unit]];
  const text = (g: number) => `${formatWeight(g, unit)} ${unit}`;
  return (
    <Section title={t("suggest.step")} description={t("suggest.stepDescription")}>
      <Select value={String(stepG ?? "usual")} disabled={save.isPending} onValueChange={(v) => save.mutate(v === "usual" ? null : Number(v))}>
        <SelectTrigger className="w-full" aria-label={t("suggest.step")}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="usual">{t("suggest.usualStep", { weight: text(usualStepG(e.equipment, unit, plates)) })}</SelectItem>
          {choices.map((g) => (
            <SelectItem key={g} value={String(g)}>
              {text(g)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </Section>
  );
}
