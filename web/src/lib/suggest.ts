import type { LoggedSet } from "@/features/live/model";

import { api, type ExerciseSummary, type Plates, type RoutineSet, type SetType, type Unit } from "./api";
import { gramsPerLb } from "./units";

/** GET /api/recent: by exercise id, the user's own step and the last workouts with it, newest first. */
export type Recent = Record<string, { stepG: number | null; sessions: { routineId?: string; times: LoggedSet[][] }[] }>;

export const recentQuery = { queryKey: ["recent"], queryFn: api.recent } as const;

/** The next weight to lift, and what it comes from. */
export type Suggestion = {
  /** Every set reached its top; one or more didn't; twice in a row one was under its bottom. */
  why: "top" | "same" | "missed";
  weightG: number;
  /** Last time's working weight. */
  fromG: number;
  /** The reps `why` is about: the top of the range, or its bottom once missed; null when the sets' ranges differ. */
  reps: number | null;
  /** Which working sets were lighter last time (a pyramid's first ones, back-off sets): the weight isn't for them. */
  lighter: number[];
};

/** Sets that count for the next weight: not the warm-ups, nor the drops, lighter on purpose. */
export const isWorking = (s: { type: SetType }) => s.type === "normal" || s.type === "failure";

const inUnit = (g: number, unit: Unit) => (unit === "kg" ? g / 1000 : g / gramsPerLb);
const toGrams = (n: number, unit: Unit) => Math.round(unit === "kg" ? n * 1000 : n * gramsPerLb);

/** What a weight goes up by unless the user says otherwise: the smallest plate on each side of a bar, else 2.5 kg or 5 lb. */
export const usualStepG = (equipment: string, unit: Unit, plates: Plates) =>
  equipment === "barbell" ? 2 * Math.min(...plates.platesG) : toGrams(unit === "kg" ? 2.5 : 5, unit);

/**
 * The next weight up (1) or down (-1) from g that exists: whole steps from the bar, or from zero without one. Worked
 * out in the unit, where the steps are round.
 */
function nextWeight(g: number, by: 1 | -1, stepG: number, fromG: number, unit: Unit): number {
  const step = Math.round(inUnit(stepG, unit) * 100) / 100;
  const base = Math.round(inUnit(fromG, unit) * 100) / 100;
  const n = (inUnit(g, unit) - base) / step;
  // Grams are rounded: within a hundredth of a step is on it.
  return toGrams(base + step * (by > 0 ? Math.floor(n + 0.01) + 1 : Math.ceil(n - 0.01) - 1), unit);
}

/** The value every item shares, else null. */
const common = (ns: number[]) => (ns.every((n) => n === ns[0]) ? ns[0] : null);

/**
 * What to lift next, from the last sessions and the routine's targets:
 * - every working set reached the top of its rep range: one step more;
 * - two sessions in a row at one weight with a set under the bottom of its range: one step less;
 * - else the same weight.
 * Undefined with nothing to go on: no rep range on every working set, never done, or an exercise without weights. For
 * an assisted exercise the weight is the help, so more is less of it.
 */
export function suggest(
  e: { exercise: ExerciseSummary; targets?: RoutineSet[]; nth: number; routineId?: string },
  recent: Recent[string] | undefined,
  unit: Unit,
  plates: Plates,
): Suggestion | undefined {
  const { kind, equipment } = e.exercise;
  if (!recent || (kind !== "weight_reps" && kind !== "weighted_bodyweight" && kind !== "assisted_bodyweight")) return;
  const targets = (e.targets ?? []).filter(isWorking);
  const tops = targets.map((s) => s.repsMax ?? s.repsMin ?? 0);
  const bottoms = targets.map((s) => s.repsMin ?? s.repsMax ?? 0);
  if (!targets.length || tops.includes(0)) return;
  const at = (ns: number[], j: number) => ns[Math.min(j, ns.length - 1)];
  const assisted = kind === "assisted_bodyweight";

  const sessions = recent.sessions
    .map((s) => ({ routineId: s.routineId, sets: (s.times[e.nth] ?? s.times[0]).filter(isWorking).map((x) => ({ g: x.weightG ?? 0, reps: x.reps ?? 0 })) }))
    // Another routine may train it otherwise (heavy fives, light twelves): its sessions count when a set was in range.
    .filter((s) => s.sets.length > 0 && ((!!e.routineId && s.routineId === e.routineId) || s.sets.some((x, j) => x.reps >= at(bottoms, j) && x.reps <= at(tops, j))))
    .map(({ sets }) => ({
      sets,
      workG: assisted ? Math.min(...sets.map((x) => x.g)) : Math.max(...sets.map((x) => x.g)),
      top: sets.length >= targets.length && sets.every((x, j) => x.reps >= at(tops, j)),
      missed: sets.some((x, j) => x.reps < at(bottoms, j)),
    }));
  const [last, before] = sessions;
  if (!last) return;

  const fromG = last.workG;
  const why = last.top ? "top" : last.missed && before?.missed && before.workG === fromG ? "missed" : "same";
  let weightG = fromG;
  if (why !== "same") {
    const barG = equipment === "barbell" && kind === "weight_reps" ? plates.barG : 0;
    const harder = why === "top";
    weightG = nextWeight(fromG, harder === assisted ? -1 : 1, recent.stepG ?? usualStepG(equipment, unit, plates), barG, unit);
    // Nothing taken off an empty bar, nor off no weight at all.
    if ((!harder && weightG < barG) || (weightG <= 0 && kind === "weight_reps")) weightG = fromG;
    weightG = Math.max(weightG, 0);
  }
  // Plain bodyweight to go on with: nothing to load.
  if (!weightG && !fromG) return;
  return {
    why,
    weightG,
    fromG,
    reps: common(why === "missed" ? bottoms : tops),
    lighter: last.sets.flatMap((x, j) => (x.g === fromG ? [] : [j])),
  };
}
