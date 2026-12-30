import { Timer } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kipit-labs/kipitidy/select";

import { defaultRestS } from "@/lib/routines";
import { formatDuration } from "@/lib/units";

const choices = [0, 30, 45, 60, 75, 90, 120, 150, 180, 240, 300];

/** The rest after each set of an exercise, a quiet line under its name; null is the default. */
export function RestSelect({ name, restS, onChange }: { name: string; restS: number | null; onChange: (restS: number | null) => void }) {
  const { t } = useTranslation();
  const now = restS ?? defaultRestS;
  return (
    <Select value={restS == null ? "default" : String(restS)} onValueChange={(v) => onChange(v === "default" ? null : Number(v))}>
      <SelectTrigger
        aria-label={t("routines.restOf", { name })}
        className="-ml-1.5 h-7 w-fit gap-1 border-0 bg-transparent px-1.5 text-xs text-muted-foreground shadow-none data-[size=default]:h-7 dark:bg-transparent"
      >
        <Timer className="size-3.5" aria-hidden />
        <SelectValue>{now ? t("live.restAfter", { time: formatDuration(now) }) : t("live.noRest")}</SelectValue>
      </SelectTrigger>
      <SelectContent>
        <SelectItem value="default">{t("routines.restDefault", { time: formatDuration(defaultRestS) })}</SelectItem>
        {choices.map((s) => (
          <SelectItem key={s} value={String(s)}>
            {s === 0 ? t("routines.restOff") : formatDuration(s)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
