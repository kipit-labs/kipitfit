// The training the home page draws, invented once: the weights, estimates, plates, records and totals shown all come
// from these sets through the app's own rules.
import type { RecordKind, SetType } from "@/lib/api";
import { perSide, ramp, standardPlates } from "@/lib/plates";
import { beaten, sessionBest } from "@/lib/records";

export type HomeSet = { type: SetType; weightG: number; reps: number };

const work = (...sets: [kg: number, reps: number][]): HomeSet[] => sets.map(([kg, reps]) => ({ type: "normal", weightG: kg * 1000, reps }));

/** Ten Mondays of bench press: the top sets, oldest first. The last is the workout the page shows. */
const bench: { date: string; sets: HomeSet[] }[] = [
  { date: "2026-09-07", sets: work([90, 5], [90, 5], [90, 5]) },
  { date: "2026-09-14", sets: work([90, 6], [90, 6], [90, 5]) },
  { date: "2026-09-21", sets: work([92.5, 5], [92.5, 5], [92.5, 4]) },
  { date: "2026-09-28", sets: work([95, 5], [92.5, 5], [92.5, 5]) },
  { date: "2026-10-05", sets: work([95, 6], [95, 5], [95, 5]) },
  { date: "2026-10-12", sets: work([92.5, 6], [92.5, 6], [92.5, 6]) },
  { date: "2026-10-19", sets: work([97.5, 5], [97.5, 4], [97.5, 4]) },
  { date: "2026-10-26", sets: work([97.5, 6], [97.5, 5], [97.5, 4]) },
  { date: "2026-11-02", sets: work([100, 5], [100, 5], [100, 4]) },
  { date: "2026-11-09", sets: work([102.5, 5], [102.5, 5], [102.5, 4]) },
];

const today = bench[bench.length - 1].sets;
export const topSet = today[0];
export const lastTime = bench[bench.length - 2].sets[0];

/** Each workout's best estimated one-rep max, in grams. */
export const estimates = bench.map(({ date, sets }) => ({ date, valueG: sessionBest("weight_reps", "e1rm", sets)!.value }));

const bests = (sets: HomeSet[][]) => {
  const out: Partial<Record<RecordKind, number>> = {};
  for (const rk of ["e1rm", "weight", "set_volume", "session_volume", "reps"] as const)
    out[rk] = Math.max(...sets.map((s) => sessionBest("weight_reps", rk, s)!.value));
  return out;
};
const before = bests(bench.slice(0, -1).map((s) => s.sets));

/** What the first set of the day beats, as the app says it once ticked. */
export const setRecords = beaten("weight_reps", [topSet], before);
/** What the whole workout beats. */
export const workoutRecords = beaten("weight_reps", today, before);
/** The bests once it is saved. */
export const records = bests(bench.map((s) => s.sets));

export const barG = standardPlates.kg.barG;
/** The plates on each side of the bar for the top set, heaviest first. */
export const plates = perSide(topSet.weightG, standardPlates.kg)!.plates;

export type HomeExercise = { name: string; restS: number; reps: string; superset?: string; sets: HomeSet[] };

/** The routine, as trained that day. Names are keys of home.exercises. */
export const pushDay: HomeExercise[] = [
  { name: "bench", restS: 120, reps: "5", sets: [...ramp(topSet.weightG, standardPlates.kg).map((s) => ({ type: "warmup" as const, ...s })), ...today] },
  { name: "press", restS: 120, reps: "6–8", sets: work([57.5, 6], [57.5, 6], [55, 7]) },
  { name: "lateral", restS: 90, reps: "12–15", superset: "A", sets: work([10, 12], [10, 12], [10, 12]) },
  { name: "pushdown", restS: 90, reps: "10–12", superset: "A", sets: work([30, 12], [30, 12], [30, 10]) },
];

export const legDay: HomeExercise[] = [
  { name: "squat", restS: 120, reps: "5", sets: work([80, 5], [80, 5], [80, 5], [80, 5], [80, 5]) },
  { name: "deadlift", restS: 120, reps: "8", sets: work([70, 8], [70, 8], [70, 8]) },
  { name: "curl", restS: 90, reps: "12", sets: work([35, 12], [35, 12], [35, 10]) },
];

/** A workout's volume: weight × reps of every set but the warm-ups. */
export const volumeG = (w: HomeExercise[]) => w.reduce((n, e) => n + (sessionBest("weight_reps", "session_volume", e.sets)?.value ?? 0), 0);
export const setCount = (w: HomeExercise[]) => w.reduce((n, e) => n + e.sets.length, 0);
