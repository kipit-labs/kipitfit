import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { FloatingTextarea } from "@kipit-labs/kipitidy/floating-textarea";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";
import { ResponsiveSheet, ResponsiveSheetContent, ResponsiveSheetDescription, ResponsiveSheetFooter, ResponsiveSheetHeader, ResponsiveSheetTitle } from "@kipit-labs/kipitidy/responsive-sheet";
import { VisibilityPicker } from "@kipit-labs/social";

import type { Unit, Visibility } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { useBodyweight } from "@/lib/measurements";
import { formatDuration, formatWeight } from "@/lib/units";
import { doneSets, elapsedS, recordsOf, toWorkout, updatedRoutine, volumeOf, type Live, type RoutineUpdate } from "@/features/live/model";
import { finish } from "@/features/live/store";

import { RecordBadge } from "@/features/progress/RecordBadge";
import { exerciseName } from "@/lib/exercises";

/** Ends the live workout: summary, title, notes, what to do with the routine, then save. */
export function FinishSheet({
  open,
  onOpenChange,
  live,
  title,
  unit,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  live: Live;
  title: string;
  unit: Unit;
}) {
  const { t } = useTranslation();
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      <ResponsiveSheetContent
        // On a phone, focusing the title would raise the keyboard over Save.
        onOpenAutoFocus={(e) => {
          if (!matchMedia("(pointer: coarse)").matches) return;
          e.preventDefault();
          (e.currentTarget as HTMLElement).focus();
        }}
      >
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t(live.edit ? "live.editTitle" : "live.finishTitle")}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription className="sr-only">{t(live.edit ? "live.editTitle" : "live.finishTitle")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {/* Mounted while open, so the duration is taken when the sheet opens. */}
        {open && <Form live={live} title={title} unit={unit} />}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

function Form({ live, title: initial, unit }: { live: Live; title: string; unit: Unit }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [endedAt] = useState(() => live.edit?.endedAt ?? Date.now());
  const [title, setTitle] = useState(initial);
  const [notes, setNotes] = useState(live.edit?.notes ?? "");
  const profile = useMe().visibility;
  const bodyweightG = useBodyweight();
  const [visibility, setVisibility] = useState<Visibility>(live.edit?.visibility || profile);
  const [update, setUpdate] = useState<RoutineUpdate>("keep");
  const sets = doneSets(live);
  const unticked = live.exercises.reduce((n, e) => n + e.sets.length, 0) - sets;
  const records = live.exercises.flatMap((e, i) => recordsOf(live, i, bodyweightG).map((r) => ({ key: `${e.key}-${r.kind}`, name: exerciseName(e.exercise), r })));
  const save = () => {
    const body = updatedRoutine(live, update);
    finish(
      {
        id: live.id,
        userId: live.userId,
        // The profile's choice is stored as "follow the profile", so changing it later moves this workout too.
        workout: toWorkout(live, title.trim() || initial, notes, visibility === profile ? "" : visibility, endedAt),
        routine: body && live.routine ? { id: live.routine.id, body } : undefined,
      },
      live.userId,
    );
    navigate(live.edit ? `/workouts/${live.id}` : "/workout");
  };
  return (
    <form
      className="space-y-4 px-4"
      onSubmit={(e) => {
        e.preventDefault();
        save();
      }}
    >
      <dl className="grid grid-cols-3 gap-2 rounded-xl bg-muted p-3 text-center">
        <Fact label={t("live.duration")} value={formatDuration(elapsedS(live, endedAt))} />
        <Fact label={t("live.volume")} value={`${formatWeight(volumeOf(live, bodyweightG), unit)} ${unit}`} />
        <Fact label={t("live.sets")} value={String(sets)} />
      </dl>
      {records.length > 0 && (
        <section className="space-y-2" aria-label={t("live.newRecords", { count: records.length })}>
          <h3 className="text-sm font-medium">{t("live.newRecords", { count: records.length })}</h3>
          <ul className="space-y-1.5">
            {records.map(({ key, name, r }) => (
              <li key={key} className="flex items-center justify-between gap-2 text-sm">
                <span className="min-w-0 truncate">{name}</span>
                <RecordBadge kind={r.kind} value={r.value} unit={unit} />
              </li>
            ))}
          </ul>
        </section>
      )}
      <FloatingInput label={t("live.title")} required maxLength={100} value={title} onChange={(e) => setTitle(e.target.value)} />
      <FloatingTextarea label={t("routines.notes")} maxLength={1000} value={notes} onChange={(e) => setNotes(e.target.value)} />
      <VisibilityPicker of="item" value={visibility} onChange={setVisibility} />
      {live.routine && (
        <fieldset className="space-y-2">
          <legend className="mb-2 text-sm font-medium">{t("live.updateRoutine", { name: live.routine.name })}</legend>
          <Segmented value={update} onValueChange={(v) => v && setUpdate(v as RoutineUpdate)} className="w-full">
            <SegmentedItem value="keep" className="flex-1">{t("live.updateKeep")}</SegmentedItem>
            <SegmentedItem value="weights" className="flex-1">{t("live.updateWeights")}</SegmentedItem>
            <SegmentedItem value="sets" className="flex-1">{t("live.updateSets")}</SegmentedItem>
          </Segmented>
          <p className="text-sm text-muted-foreground">{t(`live.update_${update}`)}</p>
        </fieldset>
      )}
      {sets === 0 ? (
        <p role="alert" className="text-sm text-destructive">
          {t("errors.workout_empty")}
        </p>
      ) : (
        unticked > 0 && <p className="text-sm text-muted-foreground">{t("live.unticked", { count: unticked })}</p>
      )}
      <ResponsiveSheetFooter className="sticky bottom-0 -mx-4">
        <Button type="submit" size="lg" disabled={sets === 0}>
          {t(live.edit ? "live.saveEdit" : "live.save")}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
}

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="font-semibold tabular-nums">{value}</dd>
    </div>
  );
}
