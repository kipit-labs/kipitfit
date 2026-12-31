import { ChevronDown, Plus, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, useNavigate } from "react-router";
import { cn } from "cn";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";

import type { Unit } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { exerciseName } from "@/lib/exercises";
import { useLg } from "@/lib/media";
import { useBodyweight } from "@/lib/measurements";
import { formatDuration, formatWeight } from "@/lib/units";
import { Body } from "@/features/layout/Page";
import { doneSets, elapsedS, volumeOf, type Live as LiveState } from "@/features/live/model";
import { unlockAudio } from "@/features/live/signal";
import { dispatch, loadPrevious, setLive, useLive } from "@/features/live/store";
import { useNow } from "@/features/live/useNow";
import { ExercisePicker } from "@/features/exercises/ExercisePicker";

import { ExerciseCard } from "./ExerciseCard";
import { exerciseId } from "./ids";
import { FinishSheet } from "./FinishSheet";
import { RestPanel } from "./RestBar";

/** The live workout: the screen used at the gym. */
export function Live() {
  const me = useMe();
  const live = useLive(me.id);
  // Browsers play sound only after a tap; the rest timer's beep needs one.
  useEffect(() => {
    addEventListener("pointerdown", unlockAudio, { once: true });
    return () => removeEventListener("pointerdown", unlockAudio);
  }, []);
  // Whoever ends the workout on this screen (finish, discard) also says where to go: an edit goes back to its page.
  const [had] = useState(!!live);
  if (!live) return had ? null : <Navigate to="/workout" replace />;
  return <Screen live={live} unit={me.unit} />;
}

function Screen({ live, unit }: { live: LiveState; unit: Unit }) {
  const { t } = useTranslation();
  const bodyweightG = useBodyweight();
  const navigate = useNavigate();
  const now = useNow();
  const [adding, setAdding] = useState(false);
  const [swapping, setSwapping] = useState<number | null>(null);
  const [finishing, setFinishing] = useState(false);
  const title = live.edit?.title ?? live.routine?.name ?? t("live.defaultTitle");
  const leave = () => navigate(live.edit ? `/workouts/${live.id}` : "/workout");
  const exs = live.exercises;
  // From lg the stats and Finish sit in a rail beside the exercises, else in the header, which stays on screen.
  const lg = useLg();
  const finish = (
    <Button size={lg ? "lg" : "sm"} className={cn(lg && "w-full")} onClick={() => setFinishing(true)}>
      {t(live.edit ? "common.save" : "live.finish")}
    </Button>
  );
  const stats = (
    <dl className="grid grid-cols-3 text-center text-sm">
      <Stat label={t("live.duration")} value={formatDuration(elapsedS(live, now))} />
      <Stat label={t("live.volume")} value={`${formatWeight(volumeOf(live, bodyweightG), unit)} ${unit}`} />
      <Stat label={t("live.sets")} value={String(doneSets(live))} />
    </dl>
  );
  return (
    <Body className="pt-[max(1.5rem,env(safe-area-inset-top))]">
      <div className="lg:grid lg:grid-cols-[minmax(0,1fr)_18rem] lg:items-start lg:gap-8">
        <div className="min-w-0">
          <div className={cn("mb-4", lg ? "pt-1" : "sticky top-0 z-10 -mx-4 border-b bg-background/95 px-4 py-2 backdrop-blur")}>
            <div className="flex items-center gap-2">
              <Button variant="ghost" size="icon-sm" className="-ml-2" aria-label={t("live.minimize")} onClick={leave}>
                <ChevronDown />
              </Button>
              <h1 className={cn("min-w-0 flex-1 truncate font-heading font-semibold", lg && "text-2xl")}>{title}</h1>
              {!lg && finish}
            </div>
            {!lg && <div className="mt-1">{stats}</div>}
          </div>

          {exs.length === 0 && <p className="py-8 text-center text-sm text-muted-foreground">{t("live.empty")}</p>}
          <ol>
            {exs.map((e, i) => (
              <ExerciseCard
                key={e.key}
                live={live}
                i={i}
                unit={unit}
                joinedAbove={!!e.superset && exs[i - 1]?.superset === e.superset}
                joinedBelow={!!e.superset && exs[i + 1]?.superset === e.superset}
                onSwap={() => setSwapping(i)}
              />
            ))}
          </ol>
          <Button variant="outline" size="lg" className="mt-4 w-full" onClick={() => setAdding(true)}>
            <Plus data-icon="inline-start" />
            {t("routines.addExercises")}
          </Button>
          <ConfirmDialog
            trigger={
              <Button variant="ghost" className="mt-4 w-full text-destructive">
                <Trash2 data-icon="inline-start" />
                {t(live.edit ? "live.discardEdit" : "live.discard")}
              </Button>
            }
            title={t(live.edit ? "live.discardEditTitle" : "live.discardTitle")}
            description={t(live.edit ? "live.discardEditDescription" : "live.discardDescription")}
            confirmLabel={t("live.discardConfirm")}
            cancelLabel={t("common.cancel")}
            destructive
            onConfirm={() => {
              setLive(null);
              leave();
            }}
          />
        </div>
        {lg && (
          <aside aria-label={t("live.summary")} className="sticky top-6 space-y-4">
            <div className="space-y-4 rounded-xl border bg-card p-4">
              {stats}
              {live.rest && <RestPanel rest={live.rest} />}
              {finish}
            </div>
            {exs.length > 0 && <JumpTo live={live} />}
          </aside>
        )}

        <ExercisePicker
          open={adding}
          onOpenChange={setAdding}
          onPick={(exercises) => {
            dispatch({ type: "addExercises", exercises });
            void loadPrevious(exercises.map((e) => e.id));
          }}
        />
        <ExercisePicker
          single
          open={swapping !== null}
          onOpenChange={(o) => !o && setSwapping(null)}
          onPick={([exercise]) => {
            dispatch({ type: "swapExercise", i: swapping!, exercise });
            void loadPrevious([exercise.id]);
          }}
        />
        <FinishSheet open={finishing} onOpenChange={setFinishing} live={live} title={title} unit={unit} />
      </div>
    </Body>
  );
}

/** The rail's list of the exercises: one goes to its card, on the field of its next set to do. */
function JumpTo({ live }: { live: LiveState }) {
  const { t } = useTranslation();
  const go = (key: number) => {
    const card = document.getElementById(exerciseId(key));
    card?.scrollIntoView({ behavior: "smooth", block: "start" });
    const row = [...(card?.querySelectorAll('[role="row"]') ?? [])].find((r) => r.querySelector('button[aria-pressed="false"]'));
    row?.querySelector<HTMLElement>("input")?.focus({ preventScroll: true });
  };
  return (
    <section aria-labelledby="live-jump" className="rounded-xl border bg-card p-2">
      <h2 id="live-jump" className="px-2 pt-1 pb-2 text-xs font-medium text-muted-foreground uppercase">
        {t("live.jumpTo")}
      </h2>
      <ol>
        {live.exercises.map((e) => (
          <li key={e.key}>
            <button
              type="button"
              className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
              onClick={() => go(e.key)}
            >
              <span className="min-w-0 flex-1 truncate">{exerciseName(e.exercise)}</span>
              <span className="text-muted-foreground tabular-nums">
                {e.sets.filter((s) => s.done).length}/{e.sets.length}
              </span>
            </button>
          </li>
        ))}
      </ol>
    </section>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="font-medium tabular-nums">{value}</dd>
    </div>
  );
}
