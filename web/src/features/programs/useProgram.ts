import { useQuery } from "@tanstack/react-query";

import { useMe } from "@/lib/auth";
import { isToday, lastOf, nextDay, programsQuery } from "@/lib/programs";
import { routinesQuery } from "@/lib/routines";
import { useOutbox } from "@/features/live/store";

/** The program followed and where it stands, finishes waiting for signal included; undefined without one, or signed out. */
export function useProgram() {
  const me = useMe();
  const program = useQuery({ ...programsQuery, enabled: !!me.id }).data?.find((p) => p.startedAt);
  const routines = useQuery({ ...routinesQuery, enabled: !!program }).data?.routines;
  const { pending } = useOutbox(me.id);
  if (!program || !routines) return undefined;
  const last = lastOf(
    program,
    pending.flatMap((f) => (f.workout.program ? [{ ...f.workout.program, doneAt: f.workout.endedAt }] : [])),
  );
  const next = nextDay(program, last);
  return {
    program,
    last,
    next,
    routine: next && next !== "done" ? routines.find((r) => r.id === next.routineId) : undefined,
    doneToday: !!last && isToday(last.doneAt),
  };
}
