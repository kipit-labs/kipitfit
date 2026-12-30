import { ArrowDown, ArrowUp, Check, Gauge, Link2, Link2Off, MoreVertical, Plus, Replace, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { cn } from "cn";
import { Button } from "@kipit-labs/kipitidy/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@kipit-labs/kipitidy/dropdown-menu";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kipit-labs/kipitidy/select";

import type { Unit } from "@/lib/api";
import { exerciseName } from "@/lib/exercises";
import { useBodyweight } from "@/lib/measurements";
import { fieldsOf, setLabels, setText, weightSign } from "@/lib/sets";
import { formatDuration, formatKm, formatWeight, parseDuration, parseKm, parseWeight } from "@/lib/units";
import { ExerciseThumb } from "@/features/exercises/ExerciseMedia";
import { RecordBadge } from "@/features/progress/RecordBadge";
import { useExerciseNotes } from "@/features/routines/ExerciseNotes";
import { RestSelect } from "@/features/routines/RestSelect";
import { PlateLine } from "@/features/plates/PlateLine";
import { hint, nextRow, previousSet, recordsOf, type Live, type LiveExercise, type LiveSet } from "./model";
import { dispatch, getLive } from "./store";
import { CellInput } from "./CellInput";
import { exerciseId, rowId } from "./ids";
import { SetTypeMenu } from "./SetType";
import { SuggestionLine } from "./Suggestion";

const rpeChoices = [6, 6.5, 7, 7.5, 8, 8.5, 9, 9.5, 10];

/** Enter on a set's last field ticks it, then the next row to do takes the focus, as on a spreadsheet. */
function tickAndNext(i: number, j: number) {
  if (!getLive()!.exercises[i].sets[j].done) dispatch({ type: "toggleSet", i, j, now: Date.now() });
  const live = getLive()!;
  // Not done: a value is missing, the field stays.
  if (!live.exercises[i].sets[j].done) return;
  const next = nextRow(live, i, j);
  // The rows remount when ticked: focus after the render.
  const id = next ? rowId(live.exercises[next[0]].key, next[1]) : rowId(live.exercises[i].key, j);
  requestAnimationFrame(() =>
    document
      .getElementById(id)
      ?.querySelector<HTMLElement>(next ? "input" : "button[aria-pressed]")
      ?.focus(),
  );
}

/** The tick of a set. With a value missing it can't be done: the first empty field takes the focus instead. */
function tick(i: number, j: number, button: HTMLElement) {
  const was = getLive()!.exercises[i].sets[j].done;
  dispatch({ type: "toggleSet", i, j, now: Date.now() });
  if (was || getLive()!.exercises[i].sets[j].done) return;
  const fields = button.closest('[role="row"]')!.querySelectorAll<HTMLInputElement>("input:not([data-optional])");
  [...fields].find((f) => !f.value && !f.placeholder)?.focus();
}

/** One exercise of the live workout: its menu, notes and set table. */
export function ExerciseCard({
  live,
  i,
  unit,
  joinedAbove,
  joinedBelow,
  onSwap,
}: {
  live: Live;
  i: number;
  unit: Unit;
  joinedAbove: boolean;
  joinedBelow: boolean;
  onSwap: () => void;
}) {
  const { t } = useTranslation();
  const e: LiveExercise = live.exercises[i];
  const kind = e.exercise.kind;
  const f = fieldsOf(kind);
  const lastField = f.duration ? "duration" : f.reps ? "reps" : f.distance ? "distance" : "weight";
  const enter = (j: number, field: typeof lastField) =>
    field === lastField
      ? (ev: React.KeyboardEvent<HTMLInputElement>) => {
          // A held key repeats, and Enter also confirms an IME's composition: neither ticks.
          if (ev.key !== "Enter" || ev.repeat || ev.nativeEvent.isComposing) return;
          ev.preventDefault();
          // A typo would be ticked with the field's last good value: the focus goes to it instead.
          const bad = ev.currentTarget.closest('[role="row"]')?.querySelector<HTMLElement>('[aria-invalid="true"]');
          if (bad) bad.focus();
          else tickAndNext(i, j);
        }
      : undefined;
  const labels = setLabels(
    e.sets.map((s) => s.type),
    {
      normal: "",
      warmup: t("sets.letters.warmup"),
      drop: t("sets.letters.drop"),
      failure: t("sets.letters.failure"),
    },
  );
  const values = (f.weight ? 1 : 0) + (f.reps ? 1 : 0) + (f.duration ? 1 : 0) + (f.distance ? 1 : 0);
  const cols = cn("grid items-center gap-1.5", values === 2 ? "grid-cols-[2.5rem_1fr_4rem_4rem_2.75rem]" : "grid-cols-[2.5rem_1fr_5rem_2.75rem]");
  const last = i === live.exercises.length - 1;
  const notes = useExerciseNotes(e.notes, (text) => dispatch({ type: "exerciseNotes", i, notes: text }));
  // The next set to lift, else the last: the one to load the bar for.
  const undone = e.sets.findIndex((s) => !s.done);
  const next = undone < 0 ? e.sets.length - 1 : undone;
  const records = recordsOf(live, i, useBodyweight());
  const badges = (set: number) =>
    records.some((r) => r.set === set) && (
      <div className="mt-1 flex flex-wrap justify-end gap-1" aria-live="polite">
        {records
          .filter((r) => r.set === set)
          .map((r) => (
            <RecordBadge key={r.kind} kind={r.kind} value={r.value} unit={unit} />
          ))}
      </div>
    );
  return (
    <li
      id={exerciseId(e.key)}
      className={cn(
        "scroll-mt-24 rounded-xl border bg-card p-3 lg:scroll-mt-6",
        e.superset && "border-l-4 border-l-primary",
        joinedAbove ? "rounded-t-none [border-top-style:dashed]" : "mt-3",
        joinedBelow && "rounded-b-none border-b-0",
      )}
    >
      <div className="flex items-center gap-2">
        <Link to={`/exercises/${e.exercise.id}`} aria-label={exerciseName(e.exercise)} className="shrink-0 rounded-lg">
          <ExerciseThumb exercise={e.exercise} />
        </Link>
        <div className="min-w-0 flex-1">
          {e.superset && !joinedAbove && <p className="text-xs font-semibold text-primary">{t("routines.superset", { letter: e.superset })}</p>}
          <p className="truncate font-medium">{exerciseName(e.exercise)}</p>
          {!joinedBelow && !live.edit && (
            <RestSelect name={exerciseName(e.exercise)} restS={e.restS} onChange={(restS) => dispatch({ type: "exerciseRest", i, restS })} />
          )}
        </div>
        <DropdownMenu modal={false}>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t("routines.exerciseMenu", {
                name: exerciseName(e.exercise),
              })}
            >
              <MoreVertical />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" {...notes.menu}>
            {notes.item}
            <DropdownMenuItem disabled={i === 0} onSelect={() => dispatch({ type: "moveExercise", i, by: -1 })}>
              <ArrowUp />
              {t("routines.moveUp")}
            </DropdownMenuItem>
            <DropdownMenuItem disabled={last} onSelect={() => dispatch({ type: "moveExercise", i, by: 1 })}>
              <ArrowDown />
              {t("routines.moveDown")}
            </DropdownMenuItem>
            <DropdownMenuItem disabled={!e.superset && last} onSelect={() => dispatch({ type: "superset", i })}>
              {e.superset ? <Link2Off /> : <Link2 />}
              {t(e.superset ? "routines.leaveSuperset" : "routines.supersetWithNext")}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={onSwap}>
              <Replace />
              {t("routines.replaceExercise")}
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            {e.sets.some((s) => s.done) ? (
              <ConfirmDialog
                trigger={
                  // Keeps the menu from closing (and unmounting the dialog) on select.
                  <DropdownMenuItem variant="destructive" onSelect={(ev) => ev.preventDefault()}>
                    <Trash2 />
                    {t("routines.removeExercise")}
                  </DropdownMenuItem>
                }
                title={t("live.removeTitle", { name: exerciseName(e.exercise) })}
                description={t("live.removeDescription")}
                confirmLabel={t("live.removeConfirm")}
                cancelLabel={t("common.cancel")}
                destructive
                onConfirm={() => dispatch({ type: "removeExercise", i })}
              />
            ) : (
              <DropdownMenuItem variant="destructive" onSelect={() => dispatch({ type: "removeExercise", i })}>
                <Trash2 />
                {t("routines.removeExercise")}
              </DropdownMenuItem>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      {notes.field}
      <SuggestionLine live={live} i={i} />
      {e.exercise.equipment === "barbell" && f.weight && !live.edit && next >= 0 && (
        <PlateLine name={exerciseName(e.exercise)} weightG={e.sets[next].weightG ?? hint(live, i, next).weightG} />
      )}
      <div className="mt-3 space-y-1" role="table" aria-label={exerciseName(e.exercise)}>
        <div role="row" className={cn(cols, "text-center text-xs font-medium text-muted-foreground uppercase")}>
          <span role="columnheader">{t("sets.set")}</span>
          <span role="columnheader">{t("live.previous")}</span>
          {f.weight && <span role="columnheader">{weightSign(kind) + unit.toUpperCase()}</span>}
          {f.distance && <span role="columnheader">{t("sets.km")}</span>}
          {f.reps && <span role="columnheader">{t("sets.reps")}</span>}
          {f.duration && <span role="columnheader">{t("sets.time")}</span>}
          <span role="columnheader" className="sr-only">
            {t("live.done")}
          </span>
        </div>
        {e.sets.map((s, j) => {
          const h = hint(live, i, j);
          const prev = previousSet(live, i, j);
          const set = (patch: Partial<LiveSet>) => dispatch({ type: "updateSet", i, j, patch });
          return (
            // A tick fills fields from their hints, a suggestion taken from itself: remount so each rereads its value.
            <div key={`${e.sets.length}-${j}-${s.done}-${e.filled ?? 0}`} className={cn("-mx-1 rounded-md px-1 py-0.5", s.done && "bg-primary/10")}>
              <div role="row" id={rowId(e.key, j)} className={cols}>
                <SetTypeMenu type={s.type} label={labels[j]} onType={(type) => set({ type })}>
                  <DropdownMenuItem onSelect={() => set({ rpe: s.rpe === undefined ? null : undefined })}>
                    <Gauge />
                    {t(s.rpe === undefined ? "live.addRpe" : "live.removeRpe")}
                  </DropdownMenuItem>
                  <DropdownMenuItem variant="destructive" onSelect={() => dispatch({ type: "removeSet", i, j })}>
                    <Trash2 />
                    {t("sets.remove", { set: labels[j] })}
                  </DropdownMenuItem>
                </SetTypeMenu>
                <span className="truncate text-center text-sm text-muted-foreground tabular-nums">{prev ? setText(prev, kind, unit) : "—"}</span>
                {f.weight && (
                  <CellInput
                    inputMode="decimal"
                    // A pull-up needs no added weight.
                    data-optional={kind !== "weight_reps" || undefined}
                    aria-label={t("sets.weightOf", { set: labels[j] })}
                    onKeyDown={enter(j, "weight")}
                    placeholder={h.weightG == null ? "" : formatWeight(h.weightG, unit, true)}
                    value={s.weightG == null ? "" : formatWeight(s.weightG, unit, true)}
                    parse={(v) => parseWeight(v, unit)}
                    onValue={(weightG) => set({ weightG })}
                  />
                )}
                {f.distance && (
                  <CellInput
                    inputMode="decimal"
                    aria-label={t("sets.distanceOf", { set: labels[j] })}
                    onKeyDown={enter(j, "distance")}
                    placeholder={h.distanceM == null ? "" : formatKm(h.distanceM, true)}
                    value={s.distanceM == null ? "" : formatKm(s.distanceM, true)}
                    parse={parseKm}
                    onValue={(distanceM) => set({ distanceM })}
                  />
                )}
                {f.reps && (
                  <CellInput
                    inputMode="numeric"
                    aria-label={t("sets.repsOf", { set: labels[j] })}
                    onKeyDown={enter(j, "reps")}
                    placeholder={h.reps == null ? "" : String(h.reps)}
                    value={s.reps == null ? "" : String(s.reps)}
                    parse={parseCount}
                    onValue={(reps) => set({ reps })}
                  />
                )}
                {f.duration && (
                  <CellInput
                    inputMode="numeric"
                    aria-label={t("sets.timeOf", { set: labels[j] })}
                    onKeyDown={enter(j, "duration")}
                    placeholder={h.durationS == null ? "" : formatDuration(h.durationS)}
                    value={s.durationS == null ? "" : formatDuration(s.durationS)}
                    parse={parseDuration}
                    onValue={(durationS) => set({ durationS })}
                  />
                )}
                <Button
                  variant={s.done ? "default" : "outline"}
                  size="icon-sm"
                  className={cn("size-11 md:ml-auto md:size-8", !s.done && "text-muted-foreground/60")}
                  aria-pressed={s.done}
                  aria-label={t("live.tick", { set: labels[j] })}
                  onClick={(ev) => tick(i, j, ev.currentTarget)}
                >
                  <Check />
                </Button>
              </div>
              {s.rpe !== undefined && (
                <div className="mt-1 flex items-center justify-end gap-2 text-sm">
                  <span className="text-muted-foreground">{t("live.rpe")}</span>
                  <Select value={s.rpe == null ? "none" : String(s.rpe)} onValueChange={(v) => set({ rpe: v === "none" ? null : Number(v) })}>
                    <SelectTrigger size="sm" className="w-20" aria-label={t("live.rpeOf", { set: labels[j] })}>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="none">—</SelectItem>
                      {rpeChoices.map((r) => (
                        <SelectItem key={r} value={String(r)}>
                          {r}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              )}
              {badges(j)}
            </div>
          );
        })}
        {badges(-1)}
      </div>
      <Button variant="secondary" className="mt-2 w-full" disabled={e.sets.length >= 50} onClick={() => dispatch({ type: "addSet", i })}>
        <Plus data-icon="inline-start" />
        {t("sets.add")}
      </Button>
    </li>
  );
}

/** A whole number of reps; null when blank. */
const parseCount = (v: string) => (v.trim() === "" ? null : /^\d+$/.test(v.trim()) ? Number(v) : undefined);
