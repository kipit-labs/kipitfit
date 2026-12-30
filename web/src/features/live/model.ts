// The live workout: a pure model the device keeps in localStorage after every change.
import type { ExerciseKind, ExerciseSummary, LoggedWorkout, Plates, ProgramRef, RecordKind, Routine, RoutineInput, RoutineSet, SetType, Unit, Visibility } from "@/lib/api";
import { beaten } from "@/lib/records";
import { defaultRestS, leaveSuperset, move, relabel, supersetWithNext } from "@/lib/routines";
import { fieldsOf } from "@/lib/sets";
import { isWorking, suggest, type Recent } from "@/lib/suggest";

export type LiveSet = {
  type: SetType;
  weightG: number | null;
  reps: number | null;
  /** 6 to 10 by 0.5; undefined until the set's menu turns it on. */
  rpe?: number | null;
  durationS: number | null;
  distanceM: number | null;
  done: boolean;
};

/** A set as the server returns it, for "previous". */
export type LoggedSet = {
  type: SetType;
  weightG: number | null;
  reps: number | null;
  rpe: number | null;
  durationS: number | null;
  distanceM: number | null;
};

export type LiveExercise = {
  key: number;
  exercise: ExerciseSummary;
  superset?: string;
  notes: string;
  /** Rest after each set in seconds, null for the default. */
  restS: number | null;
  sets: LiveSet[];
  /** The routine's targets, matched to the sets by type and rank. */
  targets?: RoutineSet[];
  /** Counts the suggested weights taken, for the fields to read their new value. */
  filled?: number;
};

export type Live = {
  /** The ULID the finished workout is saved under, made at start. */
  id: string;
  /** Whose workout it is: a device can be shared. */
  userId: string;
  /** The routine it started from, as it was then. */
  routine?: Routine;
  /** The day of the program followed that it is. */
  program?: ProgramRef;
  startedAt: number;
  exercises: LiveExercise[];
  /**
   * Each exercise's sets from last time, by exercise id, one list per time it was done then. Missing until loaded,
   * and on a workout stored before it was kept per time (its flat `previous` is ignored).
   */
  lastTime?: Record<string, LoggedSet[][]>;
  /** Each exercise's bests before this workout, by exercise id; missing when never done or not loaded yet. */
  bests?: Record<string, Partial<Record<RecordKind, number>>>;
  /** What the routine's exercises' next weights come from, by exercise id; missing until loaded. */
  recent?: Recent;
  rest?: { endsAt: number; totalS: number };
  nextKey: number;
  /** A saved workout being edited: it keeps its times, title, notes and routine; no rest timer, no badges. */
  edit?: { endedAt: number; title: string; notes: string; routineId?: string; visibility: Visibility | "" };
};

const blankSet = (type: SetType = "normal"): LiveSet => ({
  type,
  weightG: null,
  reps: null,
  durationS: null,
  distanceM: null,
  done: false,
});

export function start(id: string, userId: string, now: number, routine?: Routine, recent?: Recent, program?: ProgramRef): Live {
  const live: Live = { id, userId, routine, program, startedAt: now, exercises: [], nextKey: 0 };
  if (!routine) return live;
  return {
    ...live,
    recent: recent && ofRoutine(routine, recent),
    nextKey: routine.exercises.length,
    exercises: routine.exercises.map((e, i) => ({
      key: i,
      exercise: e.exercise!,
      superset: e.superset,
      notes: e.notes,
      restS: e.restS,
      targets: e.sets,
      // Targets fill the fields as hints; the lifter types or ticks.
      sets: e.sets.length ? e.sets.map((s) => blankSet(s.type)) : [blankSet()],
    })),
  };
}

/** The part of recent about the routine's exercises: the workout is saved whole on each change. */
const ofRoutine = (r: Routine, recent: Recent): Recent =>
  Object.fromEntries(r.exercises.filter((e) => recent[e.exerciseId]).map((e) => [e.exerciseId, recent[e.exerciseId]]));

/** A saved workout loaded back to edit, all its sets done. */
export function editing(w: LoggedWorkout, userId: string): Live {
  return {
    id: w.id,
    userId,
    startedAt: Date.parse(w.startedAt),
    edit: { endedAt: Date.parse(w.endedAt), title: w.title, notes: w.notes, routineId: w.routineId, visibility: w.visibility },
    nextKey: w.exercises.length,
    exercises: w.exercises.map((e, key) => ({
      key,
      exercise: e.exercise!,
      superset: e.superset,
      notes: e.notes,
      restS: null,
      sets: e.sets.map((s) => ({ ...s, rpe: s.rpe ?? undefined, done: true })),
    })),
  };
}

/** Seconds the workout has run, or ran for one being edited. */
export const elapsedS = (live: Live, now: number) => Math.max(0, Math.floor(((live.edit?.endedAt ?? now) - live.startedAt) / 1000));

export type Action =
  | { type: "previous"; previous: NonNullable<Live["lastTime"]>; bests: NonNullable<Live["bests"]> }
  | { type: "recent"; recent: Recent }
  | { type: "useWeight"; i: number; weightG: number; lighter: number[] }
  | { type: "addExercises"; exercises: ExerciseSummary[] }
  | { type: "removeExercise"; i: number }
  | { type: "moveExercise"; i: number; by: -1 | 1 }
  | { type: "swapExercise"; i: number; exercise: ExerciseSummary }
  | { type: "superset"; i: number }
  | { type: "exerciseNotes"; i: number; notes: string }
  | { type: "exerciseRest"; i: number; restS: number | null }
  | { type: "addSet"; i: number }
  | { type: "removeSet"; i: number; j: number }
  | { type: "updateSet"; i: number; j: number; patch: Partial<LiveSet> }
  | { type: "toggleSet"; i: number; j: number; now: number }
  | { type: "restAdjust"; by: number; now: number }
  | { type: "restEnd" };

export function reduce(live: Live, a: Action): Live {
  const exs = live.exercises;
  const at = (i: number, f: (e: LiveExercise) => LiveExercise) => exs.map((e, k) => (k === i ? f(e) : e));
  switch (a.type) {
    case "previous":
      return { ...live, lastTime: { ...live.lastTime, ...Object.fromEntries(Object.entries(a.previous).filter(([, v]) => isTimes(v))) }, bests: { ...live.bests, ...a.bests } };
    case "recent":
      return live.routine ? { ...live, recent: ofRoutine(live.routine, a.recent) } : live;
    case "useWeight": {
      // The sets left to do, but those lighter last time. None is ticked: only lifting a set makes it one.
      let n = 0;
      const take = (s: LiveSet) => isWorking(s) && !a.lighter.includes(n++) && !s.done;
      return { ...live, exercises: at(a.i, (e) => ({ ...e, filled: (e.filled ?? 0) + 1, sets: e.sets.map((s) => (take(s) ? { ...s, weightG: a.weightG } : s)) })) };
    }
    case "addExercises":
      return {
        ...live,
        nextKey: live.nextKey + a.exercises.length,
        exercises: [
          ...exs,
          ...a.exercises.map((exercise, n) => ({ key: live.nextKey + n, exercise, notes: "", restS: null, sets: [blankSet()] })),
        ],
      };
    case "removeExercise":
      return { ...live, exercises: relabel(exs.filter((_, k) => k !== a.i)) };
    case "moveExercise":
      return { ...live, exercises: relabel(move(exs, a.i, a.by)) };
    case "swapExercise":
      // A new exercise keeps the slot and the set types; its values and targets don't carry over.
      return {
        ...live,
        exercises: at(a.i, (e) => ({ ...e, exercise: a.exercise, targets: undefined, sets: e.sets.map((s) => blankSet(s.type)) })),
      };
    case "superset":
      return { ...live, exercises: exs[a.i].superset ? leaveSuperset(exs, a.i) : supersetWithNext(exs, a.i) };
    case "exerciseNotes":
      return { ...live, exercises: at(a.i, (e) => ({ ...e, notes: a.notes })) };
    case "exerciseRest":
      return { ...live, exercises: at(a.i, (e) => ({ ...e, restS: a.restS })) };
    case "addSet":
      return { ...live, exercises: at(a.i, (e) => ({ ...e, sets: [...e.sets, blankSet()] })) };
    case "removeSet":
      return {
        ...live,
        exercises: at(a.i, (e) => ({ ...e, sets: e.sets.filter((_, k) => k !== a.j), targets: e.targets?.filter((_, k) => k !== a.j) })),
      };
    case "updateSet":
      return { ...live, exercises: at(a.i, (e) => ({ ...e, sets: e.sets.map((s, k) => (k === a.j ? { ...s, ...a.patch } : s)) })) };
    case "toggleSet": {
      const e = exs[a.i];
      const s = e.sets[a.j];
      if (s.done) return reduce(live, { type: "updateSet", i: a.i, j: a.j, patch: { done: false } });
      const filled = fill(s, hint(live, a.i, a.j), e.exercise.kind);
      if (!filled) return live;
      const next = { ...live, exercises: at(a.i, (x) => ({ ...x, sets: x.sets.map((y, k) => (k === a.j ? filled : y)) })) };
      // In a superset, the rest comes after its last exercise.
      const restS = e.restS ?? defaultRestS;
      if (live.edit) return next;
      if (e.superset && exs[a.i + 1]?.superset === e.superset) return next;
      return restS > 0 ? { ...next, rest: { endsAt: a.now + restS * 1000, totalS: restS } } : { ...next, rest: undefined };
    }
    case "restAdjust": {
      if (!live.rest) return live;
      const endsAt = live.rest.endsAt + a.by * 1000;
      if (endsAt <= a.now) return { ...live, rest: undefined };
      return { ...live, rest: { endsAt, totalS: Math.max(live.rest.totalS + a.by, 1) } };
    }
    case "restEnd":
      return { ...live, rest: undefined };
  }
}

/**
 * Whether v is one list of sets per time, as GET /api/previous answers now. An answer of another shape (the flat one
 * before, still in a service worker's cache) would throw at render, and once stored, at every reload.
 */
const isTimes = (v: unknown): v is LoggedSet[][] =>
  Array.isArray(v) && v.every((t) => Array.isArray(t) && t.every((s) => typeof s?.type === "string"));

/** The set of `from` matching sets[j]: the same type, the same rank among the sets of that type. */
function sameRank<T extends { type: SetType }>(sets: { type: SetType }[], j: number, from: T[] | undefined): T | undefined {
  const type = sets[j].type;
  const n = sets.slice(0, j).filter((s) => s.type === type).length;
  return from?.filter((s) => s.type === type)[n];
}

/** How many times exercise i's exercise comes before it in the workout. */
const nthTime = (live: Live, i: number) => live.exercises.slice(0, i).filter((x) => x.exercise.id === live.exercises[i].exercise.id).length;

/** The next weight for exercise i, from the routine's rep ranges and the sessions kept at the start. */
export function suggestionOf(live: Live, i: number, unit: Unit, plates: Plates) {
  const e = live.exercises[i];
  return suggest({ exercise: e.exercise, targets: e.targets, nth: nthTime(live, i), routineId: live.routine?.id }, live.recent?.[e.exercise.id], unit, plates);
}

/** Last time's set matching set j of exercise i: from the same time it was done, the n-th card the n-th, else the first. */
export function previousSet(live: Live, i: number, j: number): LoggedSet | undefined {
  const e = live.exercises[i];
  const times = live.lastTime?.[e.exercise.id];
  if (!isTimes(times)) return undefined;
  return sameRank(e.sets, j, times[nthTime(live, i)] ?? times[0]);
}

/** What the fields of set j show greyed: last time's matching set, else the routine's target. */
export function hint(live: Live, i: number, j: number): Partial<LoggedSet> {
  const prev = previousSet(live, i, j);
  if (prev) return prev;
  const e = live.exercises[i];
  const t = sameRank(e.sets, j, e.targets);
  // What neither says, the set before it does: one more set is most often the same again.
  const before = e.sets.slice(0, j).filter((s) => s.type === e.sets[j].type && [s.weightG, s.reps, s.durationS, s.distanceM].some((v) => v != null)).at(-1);
  return {
    weightG: t?.weightG ?? before?.weightG,
    reps: t?.repsMax ?? t?.repsMin ?? before?.reps,
    durationS: t?.durationS ?? before?.durationS,
    distanceM: t?.distanceM ?? before?.distanceM,
  };
}

/** s ticked done, its empty fields taken from the hint; null when a needed value is still missing. */
function fill(s: LiveSet, h: Partial<LoggedSet>, kind: ExerciseKind): LiveSet | null {
  const f = fieldsOf(kind);
  const pick = (on: boolean, v: number | null, hv: number | null | undefined) => (on ? (v ?? hv ?? null) : null);
  const out: LiveSet = {
    ...s,
    done: true,
    weightG: pick(f.weight, s.weightG, h.weightG),
    reps: pick(f.reps, s.reps, h.reps),
    durationS: pick(f.duration, s.durationS, h.durationS),
    distanceM: pick(f.distance, s.distanceM, h.distanceM),
  };
  const missing =
    (kind === "weight_reps" && out.weightG == null) ||
    (f.reps && out.reps == null) ||
    (f.duration && out.durationS == null) ||
    (f.distance && out.distanceM == null);
  return missing ? null : out;
}

/**
 * Weight × reps of the done sets that aren't warm-ups, as the server counts it: with the bodyweight, when known,
 * under a weighted bodyweight exercise, and less the assistance under an assisted one.
 */
export function volumeOf(live: Live, bodyweightG = 0): number {
  let g = 0;
  for (const e of live.exercises) {
    for (const s of e.sets) {
      if (!s.done || s.type === "warmup") continue;
      const w = s.weightG ?? 0,
        r = s.reps ?? 0;
      if (e.exercise.kind === "weight_reps") g += w * r;
      else if (e.exercise.kind === "weighted_bodyweight") g += (w + bodyweightG) * r;
      else if (e.exercise.kind === "assisted_bodyweight") g += Math.max(bodyweightG - w, 0) * r;
    }
  }
  return g;
}

/**
 * The records exercise i's done sets beat so far.
 * shortcut: an exercise done twice in a workout is judged per card, where the server sums both; fine until it shows.
 */
export const recordsOf = (live: Live, i: number, bodyweightG?: number) => {
  const e = live.exercises[i];
  // The bests of an edited workout may be its own: the server works its records out again on save.
  if (live.edit) return [];
  return beaten(e.exercise.kind, e.sets, live.bests?.[e.exercise.id], bodyweightG);
};

/** Every set row in the order they are done: down an exercise, but a superset round by round (A1, B1, A2, B2). */
function rowOrder(exs: LiveExercise[]): [number, number][] {
  const out: [number, number][] = [];
  for (let a = 0; a < exs.length; ) {
    let b = a;
    while (exs[a].superset && exs[b + 1]?.superset === exs[a].superset) b++;
    const rounds = Math.max(...exs.slice(a, b + 1).map((e) => e.sets.length));
    for (let r = 0; r < rounds; r++) for (let k = a; k <= b; k++) if (r < exs[k].sets.length) out.push([k, r]);
    a = b + 1;
  }
  return out;
}

/** The next set row to do after set j of exercise i, in the order they are done; null when none is left. */
export function nextRow(live: Live, i: number, j: number): [number, number] | null {
  const order = rowOrder(live.exercises);
  const at = order.findIndex(([k, r]) => k === i && r === j);
  return order.slice(at + 1).find(([k, r]) => !live.exercises[k].sets[r].done) ?? null;
}

export const doneSets = (live: Live) => live.exercises.reduce((n, e) => n + e.sets.filter((s) => s.done).length, 0);

/** The exercises and done sets to save; exercises with none are left out. */
function doneExercises(live: Live) {
  return relabel(
    live.exercises
      .map((e) => ({ ...e, sets: e.sets.filter((s) => s.done) }))
      .filter((e) => e.sets.length > 0),
  );
}

export type WorkoutBody = {
  title: string;
  notes: string;
  /** "" follows the profile's. */
  visibility: Visibility | "";
  routineId?: string;
  program?: ProgramRef;
  startedAt: string;
  endedAt: string;
  exercises: {
    exerciseId: string;
    superset?: string;
    notes: string;
    sets: (Omit<LoggedSet, "rpe"> & { rpe?: number | null })[];
  }[];
};

/** The PUT /api/workouts/{id} body of the finished workout. */
export function toWorkout(live: Live, title: string, notes: string, visibility: Visibility | "", endedAt: number): WorkoutBody {
  return {
    title,
    notes,
    visibility,
    routineId: live.edit ? live.edit.routineId : live.routine?.id,
    program: live.program,
    startedAt: new Date(live.startedAt).toISOString(),
    endedAt: new Date(Math.max(endedAt, live.startedAt)).toISOString(),
    exercises: doneExercises(live).map((e) => ({
      exerciseId: e.exercise.id,
      superset: e.superset,
      notes: e.notes,
      sets: e.sets.map((s) => ({
        type: s.type,
        weightG: s.weightG,
        reps: s.reps,
        rpe: s.rpe ?? null,
        durationS: s.durationS,
        distanceM: s.distanceM,
      })),
    })),
  };
}

export type RoutineUpdate = "keep" | "weights" | "sets";

/**
 * The routine rewritten from the finished workout, or null to leave it:
 * "weights" copies each done working set's weight onto the routine set of the
 * same type and rank of the same exercise; "sets" replaces its exercises and sets.
 */
export function updatedRoutine(live: Live, mode: RoutineUpdate): RoutineInput | null {
  const r = live.routine;
  if (!r || mode === "keep") return null;
  const base = { name: r.name, notes: r.notes, folderId: r.folderId };
  const strip = (e: Routine["exercises"][number]) => ({
    exerciseId: e.exerciseId,
    superset: e.superset,
    restS: e.restS,
    notes: e.notes,
    sets: e.sets,
  });
  if (mode === "sets") {
    return {
      ...base,
      exercises: doneExercises(live).map((e) => ({
        exerciseId: e.exercise.id,
        superset: e.superset,
        restS: e.restS,
        notes: e.notes,
        sets: e.sets.map((s) => ({
          type: s.type,
          weightG: s.weightG,
          repsMin: s.reps,
          repsMax: s.reps,
          durationS: s.durationS,
          distanceM: s.distanceM,
        })),
      })),
    };
  }
  // The n-th time an exercise appears in the routine matches its n-th time in the workout.
  const seen: Record<string, number> = {};
  return {
    ...base,
    exercises: r.exercises.map((re) => {
      const n = (seen[re.exerciseId] = (seen[re.exerciseId] ?? -1) + 1);
      const le = live.exercises.filter((e) => e.exercise.id === re.exerciseId)[n];
      return {
        ...strip(re),
        sets: re.sets.map((t, j) => {
          const s = sameRank(re.sets, j, le?.sets);
          return s?.done && s.weightG != null && t.type !== "warmup" ? { ...t, weightG: s.weightG } : t;
        }),
      };
    }),
  };
}
