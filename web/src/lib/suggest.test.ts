import { describe, expect, it } from "vitest";

import type { ExerciseKind, ExerciseSummary, RoutineSet, SetType, Unit } from "./api";
import { standardPlates } from "./plates";
import { suggest, type Recent } from "./suggest";
import { gramsPerLb } from "./units";

const kg = (n: number) => n * 1000;
const lb = (n: number) => Math.round(n * gramsPerLb);
const target = (repsMin: number | null, repsMax: number | null, type: SetType = "normal"): RoutineSet => ({ type, repsMin, repsMax });
const set = (weightG: number | null, reps: number, type: SetType = "normal") => ({ type, weightG, reps, rpe: null, durationS: null, distanceM: null });
type Sets = ReturnType<typeof set>[];
const session = (sets: Sets, routineId?: string) => ({ routineId, times: [sets] });
/** Three sets at one weight. */
const at = (g: number, ...reps: number[]) => session(reps.map((r) => set(g, r)));

type Case = {
  sessions: Recent[string]["sessions"];
  targets?: RoutineSet[];
  kind?: ExerciseKind;
  equipment?: string;
  unit?: Unit;
  stepG?: number | null;
  nth?: number;
  routineId?: string;
};
function run({ sessions, targets = [target(8, 12), target(8, 12), target(8, 12)], kind = "weight_reps", equipment = "dumbbell", unit = "kg", stepG = null, nth = 0, routineId }: Case) {
  const exercise = { id: "e", kind, equipment } as ExerciseSummary;
  return suggest({ exercise, targets, nth, routineId }, { stepG, sessions }, unit, standardPlates[unit]);
}

describe("the next weight", () => {
  it("goes up once every set reached the top of its range", () => {
    expect(run({ sessions: [at(kg(20), 12, 12, 12)] })).toEqual({ why: "top", weightG: kg(22.5), fromG: kg(20), reps: 12, lighter: [] });
    expect(run({ sessions: [at(kg(20), 13, 12, 15)] })).toMatchObject({ why: "top", weightG: kg(22.5) });
  });

  it("stays when a set fell short, was skipped, or missed only once", () => {
    for (const reps of [[12, 12, 11], [12, 12], [12, 9, 7]]) expect(run({ sessions: [at(kg(20), ...reps)] })).toMatchObject({ why: "same", weightG: kg(20), reps: 12 });
    // Missed twice, but not at the same weight.
    expect(run({ sessions: [at(kg(20), 8, 7, 6), at(kg(22.5), 8, 7, 6)] })).toMatchObject({ why: "same", weightG: kg(20) });
    // The miss was before a better session.
    expect(run({ sessions: [at(kg(20), 9, 8, 8), at(kg(20), 8, 7, 6)] })).toMatchObject({ why: "same" });
  });

  it("goes down after two misses in a row at one weight", () => {
    expect(run({ sessions: [at(kg(20), 8, 7, 6), at(kg(20), 9, 8, 7)] })).toEqual({ why: "missed", weightG: kg(17.5), fromG: kg(20), reps: 8, lighter: [] });
  });

  it("leaves warm-ups and drops out, and counts sets to failure", () => {
    const sets = [set(kg(40), 5, "warmup"), set(kg(60), 12), set(kg(60), 12), set(kg(60), 12, "failure"), set(kg(40), 6, "drop")];
    expect(run({ sessions: [session(sets)], targets: [target(5, 5, "warmup"), ...[1, 2, 3].map(() => target(8, 12)), target(8, 8, "drop")] })).toMatchObject({ why: "top", weightG: kg(62.5) });
    expect(run({ sessions: [session([set(kg(40), 12, "warmup")])] })).toBeUndefined();
  });

  it("is about the heaviest sets, and says which were lighter", () => {
    const targets = [target(12, 12), target(10, 10), target(8, 8)];
    const pyramid = [set(kg(60), 12), set(kg(70), 10), set(kg(80), 8)];
    expect(run({ sessions: [session(pyramid)], targets })).toEqual({ why: "top", weightG: kg(82.5), fromG: kg(80), reps: null, lighter: [0, 1] });
  });

  it("lands on weights a bar holds, in kg and lb", () => {
    const targets = [target(5, 5)];
    const bar = { targets, equipment: "barbell" };
    expect(run({ ...bar, sessions: [at(kg(100), 5)] })?.weightG).toBe(kg(102.5));
    expect(run({ ...bar, sessions: [at(kg(101), 5)] })?.weightG).toBe(kg(102.5));
    for (const w of [45, 95, 135, 227.5, 315]) expect(run({ ...bar, unit: "lb", sessions: [at(lb(w), 5)] })?.weightG).toBe(lb(Math.floor(w / 5) * 5 + 5));
    // A lighter bar than the one in the settings still goes up.
    expect(run({ ...bar, sessions: [at(kg(15), 5)] })?.weightG).toBe(kg(17.5));
    // Not under the bar.
    expect(run({ ...bar, sessions: [at(kg(20), 4), at(kg(20), 4)], routineId: "r" })).toBeUndefined();
    const mine = { ...at(kg(20), 4), routineId: "r" };
    expect(run({ ...bar, sessions: [mine, mine], routineId: "r" })).toMatchObject({ why: "missed", weightG: kg(20) });
    expect(run({ ...bar, sessions: [{ ...mine, times: [[set(kg(22.5), 4)]] }, { ...mine, times: [[set(kg(22.5), 4)]] }], routineId: "r" })?.weightG).toBe(kg(20));
  });

  it("takes the user's own step", () => {
    expect(run({ sessions: [at(kg(12), 12, 12, 12)], stepG: kg(2) })?.weightG).toBe(kg(14));
    expect(run({ sessions: [at(lb(25), 12, 12, 12)], unit: "lb", stepG: lb(2.5) })?.weightG).toBe(lb(27.5));
    expect(run({ sessions: [at(lb(20), 12, 12, 12)], unit: "lb" })?.weightG).toBe(lb(25));
  });

  it("adds weight to a bodyweight exercise, and takes help off an assisted one", () => {
    const added = { kind: "weighted_bodyweight" as const, equipment: "body_only" };
    expect(run({ ...added, sessions: [session([set(null, 12), set(null, 12), set(null, 12)])] })).toMatchObject({ why: "top", weightG: kg(2.5), fromG: 0 });
    expect(run({ ...added, sessions: [session([set(null, 9), set(null, 9), set(null, 9)])] })).toBeUndefined();
    expect(run({ ...added, sessions: [at(kg(2.5), 8, 7, 6), at(kg(2.5), 8, 7, 6)] })).toMatchObject({ why: "missed", weightG: 0 });
    const helped = { kind: "assisted_bodyweight" as const, equipment: "machine" };
    expect(run({ ...helped, sessions: [at(kg(20), 12, 12, 12)] })).toMatchObject({ why: "top", weightG: kg(17.5) });
    expect(run({ ...helped, sessions: [at(kg(20), 8, 7, 6), at(kg(20), 8, 7, 6)] })).toMatchObject({ why: "missed", weightG: kg(22.5) });
    expect(run({ ...helped, sessions: [at(kg(2), 12, 12, 12)] })).toMatchObject({ why: "top", weightG: 0 });
    expect(run({ ...helped, sessions: [at(0, 12, 12, 12)] })).toBeUndefined();
  });

  it("says nothing without weights, a rep range or a past", () => {
    for (const kind of ["reps_only", "duration", "distance_duration"] as const) expect(run({ kind, sessions: [at(0, 12, 12, 12)] })).toBeUndefined();
    expect(run({ sessions: [] })).toBeUndefined();
    expect(run({ sessions: [at(kg(20), 12)], targets: [] })).toBeUndefined();
    expect(run({ sessions: [at(kg(20), 12, 12)], targets: [target(8, 12), target(null, null)] })).toBeUndefined();
    // One number is the whole range.
    expect(run({ sessions: [at(kg(20), 5)], targets: [target(5, null)] })).toMatchObject({ why: "top", reps: 5 });
  });

  it("skips another routine's session done in another rep range", () => {
    const heavy = session([set(kg(100), 5), set(kg(100), 5), set(kg(100), 5)], "heavy");
    const light = session([set(kg(60), 12), set(kg(60), 12), set(kg(60), 12)], "light");
    expect(run({ sessions: [heavy, light], routineId: "light" })).toMatchObject({ why: "top", weightG: kg(62.5) });
    // The same range in both counts: an A/B plan squats every day.
    expect(run({ sessions: [at(kg(80), 12, 12, 12), light], routineId: "light" })).toMatchObject({ weightG: kg(82.5) });
  });

  it("follows the card of an exercise done twice", () => {
    const twice = { times: [[set(kg(100), 5)], [set(kg(80), 12)]] };
    expect(run({ sessions: [twice], targets: [target(8, 12)], nth: 1 })).toMatchObject({ weightG: kg(82.5) });
  });
});
