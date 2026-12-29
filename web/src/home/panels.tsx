import { Heart, MessageCircle, Play, Trophy } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";

import { currentLanguage } from "@/i18n";
import { formatRecord } from "@/lib/records";
import { setLabels } from "@/lib/sets";
import { durationText } from "@/lib/stats";
import { formatDuration, formatWeight } from "@/lib/units";

import { estimates, legDay, pushDay, records, setCount, volumeG, workoutRecords, type HomeExercise } from "./data";

/** An illustration drawn from the app's screens: one image to a screen reader, described by alt. */
function Panel({ alt, className = "", children }: { alt: string; className?: string; children: ReactNode }) {
  return (
    <div role="img" aria-label={alt} className={`rounded-3xl border border-line bg-card ${className}`}>
      {children}
    </div>
  );
}

/** The routine the hero's set belongs to. */
export function RoutinePanel() {
  const { t } = useTranslation();
  const letters = { normal: "", warmup: t("sets.letters.warmup"), drop: t("sets.letters.drop"), failure: t("sets.letters.failure") };
  return (
    <Panel alt={t("home.plan.alt")} className="p-4 sm:p-6">
      <div className="flex items-center justify-between gap-4">
        <p className="font-display text-xl font-bold tracking-tight sm:text-2xl">{t("home.pushDay")}</p>
        <span className="inline-flex shrink-0 items-center gap-1.5 rounded-lg bg-teal px-3 py-2 text-sm font-semibold text-teal-ink">
          <Play className="size-4" />
          {t("routines.start")}
        </span>
      </div>
      <div className="mt-5">
        {pushDay.map((e, i) => {
          const joined = !!e.superset && pushDay[i - 1]?.superset === e.superset;
          const labels = setLabels(e.sets.map((s) => s.type), letters);
          return (
            <div key={e.name} className={`border-line py-3.5 ${joined ? "border-t [border-top-style:dashed]" : "border-t"} ${e.superset ? "border-l-4 border-l-teal pl-3" : ""}`}>
              {e.superset && !joined && <p className="mb-0.5 text-xs font-semibold text-teal">{t("routines.superset", { letter: e.superset })}</p>}
              <div className="flex items-baseline justify-between gap-3">
                <p className="font-medium">{t(`home.exercises.${e.name}`)}</p>
                <p className="shrink-0 text-sm text-ink-soft tabular-nums">
                  {e.reps} {t("home.plan.reps")}
                </p>
              </div>
              <div className="mt-2 flex items-center justify-between gap-3">
                <div className="flex flex-wrap gap-1">
                  {labels.map((l, j) => (
                    <span
                      key={j}
                      className={`grid h-7 min-w-7 place-items-center rounded-md border border-line px-1 text-xs font-semibold tabular-nums ${e.sets[j].type === "warmup" ? "text-warmup" : ""}`}
                    >
                      {l}
                    </span>
                  ))}
                </div>
                {pushDay[i + 1]?.superset !== e.superset || !e.superset ? (
                  <p className="shrink-0 text-xs text-ink-soft tabular-nums">{t("live.restAfter", { time: formatDuration(e.restS) })}</p>
                ) : null}
              </div>
            </div>
          );
        })}
      </div>
    </Panel>
  );
}

const W = 640;
const H = 300;
const [lowKg, highKg] = [100, 123];
const px = (i: number) => 24 + (i * (W - 110)) / (estimates.length - 1);
const py = (g: number) => H - 34 - ((g / 1000 - lowKg) / (highKg - lowKg)) * (H - 70);

/** The bench press's estimated one-rep max, workout by workout, and its bests. */
export function RecordsPanel() {
  const { t } = useTranslation();
  const day = (iso: string) => new Date(iso).toLocaleDateString(currentLanguage(), { day: "numeric", month: "short", timeZone: "UTC" });
  const last = estimates.length - 1;
  const top = estimates[last];
  const line = estimates.map((e, i) => `${i ? "L" : "M"}${px(i).toFixed(1)} ${py(e.valueG).toFixed(1)}`).join("");
  return (
    <Panel alt={t("home.records.alt", { from: formatRecord("e1rm", estimates[0].valueG, "kg"), to: formatRecord("e1rm", top.valueG, "kg") })} className="p-4 sm:p-6">
      <p className="font-medium">{t("home.exercises.bench")}</p>
      <p className="text-sm text-ink-soft">{t("records.kinds.e1rm")}</p>
      <svg viewBox={`0 0 ${W} ${H}`} className="mt-2 block h-auto w-full overflow-visible">
        {[100, 110, 120].map((kg) => (
          <g key={kg}>
            <line x1={24} x2={W - 50} y1={py(kg * 1000)} y2={py(kg * 1000)} stroke="var(--line)" />
            <text x={W - 42} y={py(kg * 1000) + 5} className="text-[24px] sm:text-[15px]" fill="var(--ink-soft)">
              {kg}
            </text>
          </g>
        ))}
        <path d={`${line}L${px(last)} ${py(lowKg * 1000)}L${px(0)} ${py(lowKg * 1000)}Z`} fill="var(--teal)" opacity={0.12} />
        <path d={line} fill="none" stroke="var(--teal)" strokeWidth={4} strokeLinejoin="round" strokeLinecap="round" />
        {estimates.slice(0, -1).map((e, i) => (
          <circle key={e.date} cx={px(i)} cy={py(e.valueG)} r={5} fill="var(--card)" stroke="var(--teal)" strokeWidth={3} />
        ))}
        <circle cx={px(last)} cy={py(top.valueG)} r={10} fill="#f5c518" stroke="var(--card)" strokeWidth={4} />
        <text x={px(last) - 20} y={py(top.valueG) - 16} textAnchor="end" className="font-display text-[34px] sm:text-[26px]" fontWeight={700} fill="var(--ink)">
          {formatRecord("e1rm", top.valueG, "kg")}
        </text>
        <text x={px(0)} y={H - 4} className="text-[24px] sm:text-[15px]" fill="var(--ink-soft)">
          {day(estimates[0].date)}
        </text>
        <text x={px(last)} y={H - 4} className="text-[24px] sm:text-[15px]" textAnchor="middle" fill="var(--ink-soft)">
          {day(top.date)}
        </text>
      </svg>
      <div className="mt-4 grid grid-cols-3 gap-3 border-t border-line pt-4">
        {(["weight", "set_volume", "reps"] as const).map((k) => (
          <div key={k}>
            <p className="text-xs text-ink-soft">{t(`records.kinds.${k}`)}</p>
            <p className="font-display text-xl font-bold tracking-tight tabular-nums sm:text-2xl">{formatRecord(k, records[k]!, "kg")}</p>
          </div>
        ))}
      </div>
    </Panel>
  );
}

/** Ids whose critters tell the three apart. */
const people = { ana: { id: "Ana-1690", name: "Ana" }, lea: { id: "Léa-5548", name: "Léa" }, tomas: { id: "Tomás-629", name: "Tomás" } };

function FeedCard({ who, title, when, durationS, workout, records: broken, kudos, comments }: {
  who: { id: string; name: string };
  title: string;
  when: string;
  durationS: number;
  workout: HomeExercise[];
  records: number;
  kudos: number;
  comments: number;
}) {
  const { t } = useTranslation();
  const facts = [
    [t("live.duration"), durationText(durationS)],
    [t("live.volume"), `${formatWeight(volumeG(workout), "kg")} kg`],
    [t("live.sets"), String(setCount(workout))],
  ];
  return (
    <div className="p-4 sm:p-6">
      <div className="flex items-center gap-2.5">
        <PersonAvatar person={who} />
        <div className="min-w-0 flex-1">
          <p className="text-sm font-medium">{who.name}</p>
          <p className="text-xs text-ink-soft">{when}</p>
        </div>
        {broken > 0 && (
          <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-record px-2 py-0.5 text-xs font-medium text-record-foreground">
            <Trophy className="size-3" />
            {t("history.records", { count: broken })}
          </span>
        )}
      </div>
      <p className="mt-3 font-display text-xl font-bold tracking-tight">{title}</p>
      <div className="mt-3 grid grid-cols-3 gap-2 text-sm">
        {facts.map(([label, value]) => (
          <div key={label}>
            <p className="text-xs text-ink-soft">{label}</p>
            <p className="font-medium tabular-nums">{value}</p>
          </div>
        ))}
      </div>
      <div className="mt-3 text-sm text-ink-soft">
        {workout.slice(0, 3).map((e) => (
          <p key={e.name}>{t("history.exerciseSets", { count: e.sets.length, name: t(`home.exercises.${e.name}`) })}</p>
        ))}
        {workout.length > 3 && <p>{t("feed.moreExercises", { count: workout.length - 3 })}</p>}
      </div>
      <div className="mt-4 flex gap-5 text-sm font-medium tabular-nums">
        <span className="inline-flex items-center gap-1.5 text-teal">
          <Heart className="size-4 fill-current" />
          {kudos}
        </span>
        <span className="inline-flex items-center gap-1.5 text-ink-soft">
          <MessageCircle className="size-4" />
          {comments}
        </span>
      </div>
    </div>
  );
}

/** The feed a friend sees: the hero's workout once saved, then theirs. */
export function FeedPanel() {
  const { t } = useTranslation();
  return (
    <div className="grid gap-4">
      <Panel alt={t("home.friends.alt")}>
        <FeedCard who={people.ana} title={t("home.pushDay")} when={t("home.friends.today")} durationS={3840} workout={pushDay} records={workoutRecords.length} kudos={3} comments={2} />
        <div className="space-y-3 border-t border-line p-4 text-sm sm:px-6">
          {(["lea", "tomas"] as const).map((p) => (
            <div key={p} className="flex items-start gap-2.5">
              <PersonAvatar person={people[p]} size="sm" />
              <p>
                <span className="font-medium">{people[p].name}</span> <span className="text-ink-soft">{t(`home.friends.comment.${p}`)}</span>
              </p>
            </div>
          ))}
        </div>
      </Panel>
      <Panel alt={t("home.friends.alt2")} className="hidden sm:block">
        <FeedCard who={people.tomas} title={t("home.legDay")} when={t("home.friends.yesterday")} durationS={3120} workout={legDay} records={0} kudos={2} comments={0} />
      </Panel>
    </div>
  );
}
