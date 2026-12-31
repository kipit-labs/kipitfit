import { Dumbbell } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { cn } from "cn";
import { CartesianGrid, Line, LineChart, XAxis, YAxis } from "recharts";
import { ChartContainer, ChartTooltip, ChartTooltipContent } from "@kipit-labs/kipitidy/chart";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Section } from "@kipit-labs/kipitidy/section";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";

import type { ExerciseKind, ExerciseProgress, ExerciseSession, PersonalRecord, RecordKind, Unit } from "@/lib/api";
import { repMaxes } from "@/lib/plates";
import { chartKinds, chartValue, formatRecord } from "@/lib/records";
import { setLabels, setText } from "@/lib/sets";
import { formatDuration, formatNumber, formatReps, formatWeight, weightIn } from "@/lib/units";
import { currentLanguage } from "@/i18n";

import { RecordBadge, RecordLine, RecordMark } from "@/features/progress/RecordBadge";

const shortDate = (iso: string | number) => new Date(iso).toLocaleDateString(currentLanguage(), { day: "numeric", month: "short" });
const longDate = (iso: string | number) => new Date(iso).toLocaleDateString(currentLanguage(), { dateStyle: "medium" });

export function NoHistory() {
  const { t } = useTranslation();
  return <EmptyState icon={Dumbbell} title={t("records.noHistory")} description={t("records.noHistoryDescription")} />;
}

/** A workout-by-workout line of one of the exercise's bests. */
export function ProgressChart({ kind, sessions, unit }: { kind: ExerciseKind; sessions: ExerciseSession[]; unit: Unit }) {
  const { t } = useTranslation();
  const kinds = chartKinds(kind).filter((rk) => sessions.some((s) => s.best[rk] != null));
  const [picked, setPicked] = useState<RecordKind>();
  const rk = picked && kinds.includes(picked) ? picked : kinds[0];
  if (!rk) return null;
  const data = sessions
    .filter((s) => s.best[rk] != null)
    .reverse()
    .map((s) => ({ date: Date.parse(s.startedAt), raw: s.best[rk]!, value: chartValue(rk, s.best[rk]!, unit) }));
  return (
    <Section title={t("records.chartTitle")}>
      {kinds.length > 1 && (
        <Segmented value={rk} onValueChange={(v) => v && setPicked(v as RecordKind)} className="w-full">
          {kinds.map((k) => (
            <SegmentedItem key={k} value={k} className="flex-1">
              {t(`records.short.${k}`)}
            </SegmentedItem>
          ))}
        </Segmented>
      )}
      <ChartContainer
        config={{ value: { label: t(`records.kinds.${rk}`), color: "var(--primary)" } }}
        className="aspect-auto h-48 w-full lg:h-64"
        role="img"
        aria-label={t(`records.kinds.${rk}`)}
      >
        <LineChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
          <CartesianGrid vertical={false} />
          <XAxis dataKey="date" type="number" scale="time" domain={["dataMin", "dataMax"]} tickFormatter={shortDate} tickLine={false} axisLine={false} minTickGap={24} />
          <YAxis
            width={44}
            tickLine={false}
            axisLine={false}
            domain={["auto", "auto"]}
            tickFormatter={(v: number) => (rk === "duration" ? formatDuration(v) : formatNumber(v, { maximumFractionDigits: 1 }))}
          />
          <ChartTooltip
            content={
              <ChartTooltipContent
                labelFormatter={(_, p) => longDate(p[0]?.payload.date)}
                formatter={(_v, _n, item) => (
                  <span className="flex w-full justify-between gap-3">
                    <span className="text-muted-foreground">{t(`records.short.${rk}`)}</span>
                    <span className="font-medium tabular-nums">{formatRecord(rk, item.payload.raw, unit)}</span>
                  </span>
                )}
              />
            }
          />
          <Line dataKey="value" type="monotone" stroke="var(--color-value)" strokeWidth={2} dot={{ r: 3 }} isAnimationActive={false} />
        </LineChart>
      </ChartContainer>
    </Section>
  );
}

/** The exercise's current bests, then its rep records. */
export function Records({ kind, progress, unit }: { kind: ExerciseKind; progress: ExerciseProgress; unit: Unit }) {
  const { t } = useTranslation();
  if (!progress.records.length) return <NoHistory />;
  // Not for a weighted pull-up, whose estimate counts the bodyweight.
  const max = kind === "weight_reps" ? progress.records.find((r) => r.kind === "e1rm")?.value : undefined;
  // One set often holds several rep counts: those share a row.
  const reps = progress.repRecords.reduce<{ from: number; to: number; r: ExerciseProgress["repRecords"][number] }[]>((rows, r) => {
    const last = rows.at(-1);
    if (last && last.r.weightG === r.weightG && last.r.startedAt === r.startedAt) last.to = r.reps;
    else rows.push({ from: r.reps, to: r.reps, r });
    return rows;
  }, []);
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-2">
        {progress.records.map((r) => (
          <div key={r.kind} className={cn("rounded-xl border bg-card p-3", progress.records.length % 2 && "first:col-span-2")}>
            <p className="text-xs text-muted-foreground">{t(`records.kinds.${r.kind}`)}</p>
            <p className="mt-1 text-lg font-semibold tabular-nums">{formatRecord(r.kind, r.value, unit)}</p>
            <p className="text-xs text-muted-foreground">{[detail(r, kind, unit), longDate(r.startedAt)].filter(Boolean).join("\u2003")}</p>
          </div>
        ))}
      </div>
      {max && (
        <Section title={t("records.repMaxes")} description={t("records.repMaxesDescription")}>
          <ol className="grid grid-cols-5 gap-2 text-center tabular-nums" aria-label={t("records.repMaxes")}>
            {repMaxes(max).map((r) => (
              <li key={r.reps} className="rounded-lg bg-muted/50 py-2">
                <span className="block text-xs text-muted-foreground">{t("records.repsCount", { count: r.reps })}</span>{" "}
                {/* An estimate: whole numbers. */}
                <span className="font-semibold">{formatNumber(weightIn(r.weightG, unit), { maximumFractionDigits: 0 })}</span>
              </li>
            ))}
          </ol>
        </Section>
      )}
      {progress.repRecords.length > 0 && (
        <Section title={t("records.repRecords")} description={t("records.repRecordsDescription")}>
          <table className="w-full text-sm">
            <thead className="text-xs text-muted-foreground">
              <tr>
                <th className="pb-1 text-left font-normal">{t("records.reps")}</th>
                <th className="pb-1 text-right font-normal">{t("records.weight", { unit })}</th>
                <th className="pb-1 text-right font-normal">{t("records.date")}</th>
              </tr>
            </thead>
            <tbody className="tabular-nums">
              {reps.map(({ from, to, r }) => (
                <tr key={from} className="border-t">
                  <td className="py-1.5">{formatReps(from, to)}</td>
                  <td className="py-1.5 text-right font-medium">{formatWeight(r.weightG, unit)}</td>
                  <td className="py-1.5 text-right text-muted-foreground">{longDate(r.startedAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </Section>
      )}
    </div>
  );
}

/** The set a record was set with, when it says more than the value: nothing for a workout total or a lone value. */
function detail(r: PersonalRecord, kind: ExerciseKind, unit: Unit): string {
  if (r.set < 0 || (r.weightG == null && kind !== "distance_duration")) return "";
  return setText(r, kind, unit, true);
}

/** Every workout the exercise was done in, newest first, with the records it beat. */
export function History({ kind, sessions, unit }: { kind: ExerciseKind; sessions: ExerciseSession[]; unit: Unit }) {
  const { t } = useTranslation();
  if (!sessions.length) return <NoHistory />;
  const letters = { normal: "", warmup: t("sets.letters.warmup"), drop: t("sets.letters.drop"), failure: t("sets.letters.failure") };
  return (
    <ul className="space-y-2">
      {sessions.map((s) => {
        const labels = setLabels(
          s.sets.map((x) => x.type),
          letters,
        );
        return (
          <li key={s.workoutId}>
            <Section
              title={
                <Link to={`/workouts/${s.workoutId}`} className="underline-offset-4 hover:underline">
                  {s.title}
                </Link>
              }
              description={longDate(s.startedAt)}
            >
              {s.records.length > 0 && <RecordLine kinds={s.records.map((r) => r.kind)} />}
              <ol className="space-y-1 text-sm tabular-nums">
                {s.sets.map((x, i) => (
                  <li key={i} className="flex gap-3">
                    <span className="w-5 text-center text-muted-foreground">{labels[i]}</span>
                    <span>{setText(x, kind, unit, true)}</span>
                    {s.records.some((r) => r.set === i) && <RecordMark />}
                  </li>
                ))}
              </ol>
            </Section>
          </li>
        );
      })}
    </ul>
  );
}

/** From lg, the History tab as one table: a workout a row, its sets on one line. */
export function HistoryTable({ kind, sessions, unit }: { kind: ExerciseKind; sessions: ExerciseSession[]; unit: Unit }) {
  const { t } = useTranslation();
  if (!sessions.length) return <NoHistory />;
  const letters = { normal: "", warmup: t("sets.letters.warmup"), drop: t("sets.letters.drop"), failure: t("sets.letters.failure") };
  return (
    <Table aria-label={t("exercises.tabs.history")}>
      <TableHeader>
        <TableRow>
          <TableHead>{t("records.date")}</TableHead>
          <TableHead>{t("nav.workout")}</TableHead>
          <TableHead>{t("live.sets")}</TableHead>
          <TableHead>{t("exercises.tabs.records")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {sessions.map((s) => {
          const labels = setLabels(
            s.sets.map((x) => x.type),
            letters,
          );
          return (
            <TableRow key={s.workoutId}>
              <TableCell className="text-muted-foreground tabular-nums">{longDate(s.startedAt)}</TableCell>
              <TableCell className="font-medium">
                <Link to={`/workouts/${s.workoutId}`} className="underline-offset-4 hover:underline">
                  {s.title}
                </Link>
              </TableCell>
              <TableCell className="whitespace-normal tabular-nums">
                {s.sets.map((x, i) => (
                  <span key={i} className="mr-3 inline-flex items-center gap-1 whitespace-nowrap">
                    {labels[i] && <span className="text-muted-foreground">{labels[i]}</span>}
                    {setText(x, kind, unit, true)}
                    {s.records.some((r) => r.set === i) && <RecordMark />}
                  </span>
                ))}
              </TableCell>
              <TableCell className="whitespace-normal">
                <div className="flex flex-wrap gap-1">
                  {s.records.map((r) => (
                    <RecordBadge key={r.kind} kind={r.kind} value={r.value} unit={unit} />
                  ))}
                </div>
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
