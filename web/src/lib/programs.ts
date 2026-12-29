import { api, type Program, type ProgramRef } from "./api";

export const programsQuery = { queryKey: ["programs"], queryFn: api.programs } as const;

type Spot = { week: number; day: number };

/** Whether a comes after b in a program. */
const after = (a: Spot, b: Spot) => a.week > b.week || (a.week === b.week && a.day > b.day);

/** The furthest day done of p: the server's, or one of the finishes still waiting to be sent. */
export const lastOf = (p: Program, waiting: (ProgramRef & { doneAt: string })[]) =>
  waiting.filter((w) => w.id === p.id).reduce<Program["last"]>((last, w) => (!last || after(w, last) ? w : last), p.last);

/** Whether iso is today on this device's clock. */
export const isToday = (iso: string) => new Date(iso).toDateString() === new Date().toDateString();

export type NextDay = Spot & { routineId: string; /** Its place in the week, from 0: days can have holes. */ index: number };

/** The day after last in p, by order and never by date; "done" past its last week, null with no day left in it. */
export function nextDay(p: Program, last: Spot | null): NextDay | "done" | null {
  if (!p.days.length) return null;
  const later = last ? p.days.findIndex((d) => d.day > last.day) : 0;
  const week = (last?.week ?? 0) + (later < 0 ? 1 : 0);
  const index = Math.max(later, 0);
  return week >= p.weeks ? "done" : { ...p.days[index], week, index };
}
