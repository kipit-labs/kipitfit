import { useInfiniteQuery } from "@tanstack/react-query";
import { ChevronLeft, Clock, History as HistoryIcon, SearchX, Trophy, Weight } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useLocation, useNavigate } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Meta, MetaItem } from "@kipit-labs/kipitidy/meta";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { Table, TableBody, TableCaption, TableCell, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";

import { api, type LoggedWorkout, type Unit } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { exerciseName } from "@/lib/exercises";
import { useLg } from "@/lib/media";
import { nextSort, sortBy, type Sort } from "@/lib/sort";
import { durationText } from "@/lib/stats";
import { formatWeight, formatWhen as when } from "@/lib/units";
import { currentLanguage } from "@/i18n";

import { SortHead } from "@/features/layout/SortHead";

const secondsOf = (w: LoggedWorkout) => Math.round((Date.parse(w.endedAt) - Date.parse(w.startedAt)) / 1000);
const durationOf = (w: LoggedWorkout) => durationText(secondsOf(w));
const setCount = (w: LoggedWorkout) => w.exercises.reduce((n, e) => n + e.sets.length, 0);

export function Back({ to, label }: { to: string; label: string }) {
  const navigate = useNavigate();
  // Back keeps where the list was; a direct visit has no history to go back to.
  const first = useLocation().key === "default";
  return (
    <Button variant="ghost" size="sm" className="-ml-2 mb-2" onClick={() => (first ? navigate(to, { replace: true }) : navigate(-1))}>
      <ChevronLeft data-icon="inline-start" />
      {label}
    </Button>
  );
}

/** Past workouts, newest first, a page at a time: cards on phones, a table to sort from lg. */
export function History() {
  const { t } = useTranslation();
  const { unit } = useMe();
  const lg = useLg();
  const list = useInfiniteQuery({
    queryKey: ["workouts"],
    queryFn: ({ pageParam }) => api.workouts(pageParam),
    initialPageParam: "",
    getNextPageParam: (p) => p.next,
  });
  const workouts = list.data?.pages.flatMap((p) => p.workouts) ?? [];
  return (
    <>
      <PageHeader title={t("history.title")} className="mb-6" />
      {list.isPending ? (
        <Loading className="py-12" />
      ) : list.isError ? (
        <EmptyState icon={SearchX} title={errorMessage(list.error)} action={<Button onClick={() => list.refetch()}>{t("common.retry")}</Button>} />
      ) : workouts.length === 0 ? (
        <EmptyState icon={HistoryIcon} title={t("history.emptyTitle")} description={t("history.emptyDescription")} />
      ) : lg ? (
        <WorkoutTable workouts={workouts} unit={unit} more={list.hasNextPage} />
      ) : (
        <div className="space-y-6">
          {byMonth(workouts).map(([month, ws]) => (
            <section key={month} aria-label={month}>
              <h2 className="mb-2 text-sm font-medium text-muted-foreground first-letter:uppercase">{month}</h2>
              <ul className="space-y-2">
                {ws.map((w) => (
                  <li key={w.id}>
                    <WorkoutCard workout={w} unit={unit} />
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      )}
      {list.hasNextPage && (
        <Button variant="outline" className="mt-4 w-full" loading={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>
          {t("history.more")}
        </Button>
      )}
    </>
  );
}

/** The workouts under each month's name, in the order given. */
function byMonth(workouts: LoggedWorkout[]): [string, LoggedWorkout[]][] {
  const months = new Map<string, LoggedWorkout[]>();
  for (const w of workouts) {
    const month = new Date(w.startedAt).toLocaleDateString(currentLanguage(), { month: "long", year: "numeric" });
    months.set(month, [...(months.get(month) ?? []), w]);
  }
  return [...months];
}

export function WorkoutCard({ workout: w, unit }: { workout: LoggedWorkout; unit: Unit }) {
  const { t } = useTranslation();
  return (
    <Link to={`/workouts/${w.id}`} className="block rounded-xl border bg-card p-4 transition-colors hover:bg-muted">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="truncate font-medium">{w.title}</p>
          <p className="text-xs text-muted-foreground">{when(w.startedAt)}</p>
        </div>
        {w.records.length > 0 && (
          <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-record px-2 py-0.5 text-xs font-medium text-record-foreground">
            <Trophy className="size-3" aria-hidden />
            {t("history.records", { count: w.records.length })}
          </span>
        )}
      </div>
      <Meta className="mt-2 text-sm font-medium text-foreground tabular-nums">
        <MetaItem icon={Clock}>{durationOf(w)}</MetaItem>
        <MetaItem icon={Weight}>
          {formatWeight(w.volumeG, unit)} {unit}
        </MetaItem>
        <MetaItem>{t("history.sets", { count: setCount(w) })}</MetaItem>
      </Meta>
      <p className="line-clamp-2 text-sm text-muted-foreground">{w.exercises.map((e) => exerciseName(e.exercise)).join(", ")}</p>
    </Link>
  );
}

export function Facts({ workout: w, unit }: { workout: LoggedWorkout; unit: Unit }) {
  const { t } = useTranslation();
  const facts = [
    [t("live.duration"), durationOf(w)],
    [t("live.volume"), `${formatWeight(w.volumeG, unit)} ${unit}`],
    [t("live.sets"), String(setCount(w))],
  ];
  return (
    <dl className="mt-3 grid max-w-xl grid-cols-3 gap-2 text-sm">
      {facts.map(([label, value]) => (
        <div key={label}>
          <dt className="text-xs text-muted-foreground">{label}</dt>
          <dd className="font-medium tabular-nums">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

type Column = "date" | "title" | "duration" | "volume" | "sets" | "records";
const columnValue: Record<Column, (w: LoggedWorkout) => number | string> = {
  date: (w) => Date.parse(w.startedAt),
  title: (w) => w.title,
  duration: secondsOf,
  volume: (w) => w.volumeG,
  sets: setCount,
  records: (w) => w.records.length,
};

/**
 * The workouts as a table, sorted by the column picked.
 * shortcut: sorts the pages loaded so far, and says so; sort on the server once someone misses it.
 */
function WorkoutTable({ workouts, unit, more }: { workouts: LoggedWorkout[]; unit: Unit; more: boolean }) {
  const { t } = useTranslation();
  const [sort, setSort] = useState<Sort<Column>>({ key: "date", dir: "desc" });
  const rows = sortBy(workouts, columnValue[sort.key], sort.dir);
  const head = (column: Column, label: string, className?: string) => (
    <SortHead
      sort={sort}
      column={column}
      first={column === "title" ? "asc" : "desc"}
      onSort={(c, f) => setSort(nextSort(sort, c, f))}
      className={className}
    >
      {label}
    </SortHead>
  );
  return (
    <Table aria-label={t("history.title")}>
      {more && sort.key !== "date" && <TableCaption>{t("history.sortedAmong", { count: workouts.length })}</TableCaption>}
      <TableHeader>
        <TableRow>
          {head("date", t("records.date"))}
          {head("title", t("history.workout"))}
          {head("duration", t("live.duration"), "text-right")}
          {head("volume", t("live.volume"), "text-right")}
          {head("sets", t("live.sets"), "text-right")}
          {head("records", t("exercises.tabs.records"), "text-right")}
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((w) => (
          <TableRow key={w.id}>
            <TableCell className="text-muted-foreground tabular-nums">{when(w.startedAt)}</TableCell>
            <TableCell className="max-w-64 truncate font-medium">
              <Link to={`/workouts/${w.id}`} className="underline-offset-4 hover:underline">
                {w.title}
              </Link>
            </TableCell>
            <TableCell className="text-right tabular-nums">{durationOf(w)}</TableCell>
            <TableCell className="text-right tabular-nums">{`${formatWeight(w.volumeG, unit)} ${unit}`}</TableCell>
            <TableCell className="text-right tabular-nums">{setCount(w)}</TableCell>
            <TableCell className="text-right tabular-nums">
              {w.records.length > 0 && (
                <span className="inline-flex items-center gap-1 rounded-full bg-record px-2 py-0.5 text-xs font-medium text-record-foreground">
                  <Trophy className="size-3" aria-hidden />
                  {w.records.length}
                </span>
              )}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
