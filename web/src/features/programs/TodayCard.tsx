import { Play } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { Section } from "@kipit-labs/kipitidy/section";

import type { Routine } from "@/lib/api";
import { exerciseName } from "@/lib/exercises";
import { useProgram } from "./useProgram";

/** Today's workout in the program followed, ready to start; nothing without a program. */
export function TodayCard({ begin }: { begin: (routine: Routine) => void }) {
  const { t } = useTranslation();
  const p = useProgram();
  if (!p) return null;
  const { program, next, routine, doneToday } = p;
  const name = (
    <Link to="/programs" className="underline-offset-4 hover:underline">
      {program.name}
    </Link>
  );
  if (!next || next === "done" || !routine) {
    const title = t(next === "done" ? "programs.finished" : "programs.noDays");
    return (
      <Section role="region" aria-label={title} title={title} description={name} className="mb-4">
        <Button variant="outline" asChild>
          <Link to="/programs">{t("programs.title")}</Link>
        </Button>
      </Section>
    );
  }
  const title = t(doneToday ? "programs.doneToday" : "programs.today");
  return (
    <Section
      role="region"
      aria-label={title}
      title={title}
      description={
        <>
          {name}&emsp;{t("programs.at", { week: next.week + 1, weeks: program.weeks, day: next.index + 1, days: program.days.length })}
        </>
      }
      className="mb-4"
    >
      <div>
        <p className="font-medium">{doneToday ? t("programs.next", { name: routine.name }) : routine.name}</p>
        <p className="line-clamp-2 text-sm text-muted-foreground">
          {routine.exercises.map((e) => exerciseName(e.exercise)).join(", ") || t("routines.noExercises")}
        </p>
      </div>
      <Button
        size="lg"
        variant={doneToday ? "outline" : "default"}
        className="w-full"
        disabled={routine.exercises.length === 0}
        aria-label={t("programs.startNamed", { name: routine.name })}
        onClick={() => begin(routine)}
      >
        <Play data-icon="inline-start" />
        {t("programs.startWorkout")}
      </Button>
    </Section>
  );
}
