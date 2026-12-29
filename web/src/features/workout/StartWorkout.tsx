import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kipit-labs/kipitidy/alert-dialog";

import type { LoggedWorkout, Routine } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { recentQuery } from "@/lib/suggest";
import { editing, start } from "@/features/live/model";
import { getLive, loadPrevious, loadRecent, setLive } from "@/features/live/store";
import { ulid } from "@/features/live/ulid";
import { useProgram } from "@/features/programs/useProgram";

/**
 * Starts a live workout, empty, from a routine, or a saved one to edit. One runs per device: with one
 * already going, a dialog asks to resume it or discard it and start.
 */
export function useStartWorkout(): [(routine?: Routine, workout?: LoggedWorkout) => void, React.ReactNode] {
  const { t } = useTranslation();
  const me = useMe();
  const navigate = useNavigate();
  const qc = useQueryClient();
  // Asked for before any start, so it's there to start from with no signal.
  const recent = useQuery({ ...recentQuery, enabled: !!me.id }).data;
  const followed = useProgram();
  const [asking, setAsking] = useState<{ routine?: Routine; workout?: LoggedWorkout } | null>(null);
  const go = (routine?: Routine, workout?: LoggedWorkout) => {
    if (workout) setLive(editing(workout, me.id));
    else {
      // The due routine is the program's workout, wherever it's started from.
      const due = routine && followed?.routine?.id === routine.id && followed.next && followed.next !== "done" ? followed.next : undefined;
      setLive(start(ulid(), me.id, Date.now(), routine, recent, due && { id: followed!.program.id, week: due.week, day: due.day }));
      if (routine) void loadRecent(qc);
      void loadPrevious(routine?.exercises.map((e) => e.exerciseId) ?? []);
    }
    navigate("/live");
  };
  const begin = (routine?: Routine, workout?: LoggedWorkout) =>
    getLive()?.userId === me.id ? setAsking({ routine, workout }) : go(routine, workout);
  const dialog = (
    <AlertDialog open={!!asking} onOpenChange={(o) => !o && setAsking(null)}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("live.inProgressTitle")}</AlertDialogTitle>
          <AlertDialogDescription>{t("live.inProgressDescription")}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
          <AlertDialogAction variant="outline" onClick={() => go(asking?.routine, asking?.workout)}>
            {t("live.discardAndStart")}
          </AlertDialogAction>
          <AlertDialogAction onClick={() => navigate("/live")}>{t("live.resume")}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
  return [begin, dialog];
}
