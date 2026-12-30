import { describe, expect, it } from "vitest";

import type { ExerciseSummary, Routine } from "@/lib/api";

import { doneSets, editing, elapsedS, hint, nextRow, previousSet, recordsOf, reduce, start, toWorkout, updatedRoutine, suggestionOf, volumeOf, type Live } from "./model";
import { ulid } from "./ulid";
import { standardPlates } from "@/lib/plates";

const ex = (id: string, kind: ExerciseSummary["kind"] = "weight_reps"): ExerciseSummary => ({
  id,
  name: id,
  kind,
  category: "strength",
  equipment: "barbell",
  primaryMuscles: ["chest"],
  secondaryMuscles: [],
  custom: false,
  archived: false,
});
const bench = ex("bench"), fly = ex("fly"), plank = ex("plank", "duration");

const routine: Routine = {
  id: "r1",
  name: "Push",
  notes: "",
  folderId: "f1",
  exercises: [
    {
      exerciseId: "bench",
      exercise: bench,
      restS: 90,
      notes: "",
      sets: [
        { type: "warmup", weightG: 40000, repsMin: 10, repsMax: 10 },
        { type: "normal", weightG: 80000, repsMin: 5, repsMax: 8 },
      ],
    },
    { exerciseId: "fly", exercise: fly, superset: "A", restS: null, notes: "", sets: [{ type: "normal", weightG: 20000, repsMin: 12, repsMax: 12 }] },
    { exerciseId: "plank", exercise: plank, superset: "A", restS: 0, notes: "", sets: [{ type: "normal", durationS: 60 }] },
  ],
};

const t0 = 1_700_000_000_000;
const run = (live: Live, ...actions: Parameters<typeof reduce>[1][]) => actions.reduce(reduce, live);

describe("a suggested weight", () => {
  const lifted = (weightG: number, reps: number, type: "normal" | "warmup" = "normal") => ({ type, weightG, reps, rpe: null, durationS: null, distanceM: null });
  const recent = {
    bench: { stepG: null, sessions: [{ routineId: "r1", times: [[lifted(40000, 10, "warmup"), lifted(80000, 8)]] }] },
    other: { stepG: null, sessions: [] },
  };
  const next = (l: Live, i = 0) => suggestionOf(l, i, "kg", standardPlates.kg)?.weightG;

  it("comes from what the workout started with, or got since, and goes with the exercise", () => {
    const l = start("id", "u", t0, routine, recent);
    expect(Object.keys(l.recent!)).toEqual(["bench"]);
    expect(next(l)).toBe(82500);
    expect(next(start("id", "u", t0, routine))).toBeUndefined();
    expect(next(run(start("id", "u", t0, routine), { type: "recent", recent }))).toBe(82500);
    // Another exercise in its place, or one added, has no targets.
    expect(next(run(l, { type: "swapExercise", i: 0, exercise: fly }))).toBeUndefined();
    expect(next(run(l, { type: "addExercises", exercises: [bench] }), 3)).toBeUndefined();
    expect(run(start("id", "u", t0), { type: "recent", recent }).recent).toBeUndefined();
  });

  it("is no set lifted: shown or taken, nothing is done, counted, saved or a record", () => {
    const bests = { bench: { weight: 80000 } };
    let l = run(start("id", "u", t0, routine, recent), { type: "previous", previous: { bench: recent.bench.sessions[0].times }, bests });
    expect(l.exercises[0].sets.every((s) => s.weightG === null)).toBe(true);
    expect(hint(l, 0, 1).weightG).toBe(80000);
    l = run(l, { type: "useWeight", i: 0, weightG: 82500, lighter: [] });
    // The warm-up keeps its own.
    expect(l.exercises[0].sets.map((s) => [s.weightG, s.done])).toEqual([[null, false], [82500, false]]);
    expect([doneSets(l), volumeOf(l), recordsOf(l, 0), toWorkout(l, "t", "", "", t0).exercises]).toEqual([0, 0, [], []]);
    // Lifted, it is a set like any other.
    l = run(l, { type: "toggleSet", i: 0, j: 1, now: t0 });
    expect(toWorkout(l, "t", "", "", t0).exercises[0].sets).toMatchObject([{ weightG: 82500, reps: 8 }]);
  });

  it("leaves the sets done, and those lighter last time", () => {
    let l = run(start("id", "u", t0, routine), { type: "addSet", i: 0 }, { type: "addSet", i: 0 }, { type: "updateSet", i: 0, j: 2, patch: { weightG: 80000, reps: 5 } });
    l = run(l, { type: "toggleSet", i: 0, j: 2, now: t0 }, { type: "useWeight", i: 0, weightG: 82500, lighter: [0] });
    expect(l.exercises[0].sets.map((s) => s.weightG)).toEqual([null, null, 80000, 82500]);
  });
});

describe("a program's workout", () => {
  it("says which day it was once finished, and an edit doesn't", () => {
    const day = { id: "p", week: 1, day: 0 };
    expect(toWorkout(start("id", "u", t0, routine, undefined, day), "t", "", "", t0).program).toEqual(day);
    expect(toWorkout(start("id", "u", t0, routine), "t", "", "", t0).program).toBeUndefined();
  });
});

describe("live workout", () => {
  it("goes from a set to the next row, on into the next exercise", () => {
    const l = run(start("id", "u", t0, routine), { type: "removeSet", i: 1, j: 0 });
    expect(nextRow(l, 0, 0)).toEqual([0, 1]);
    // The fly has no set left: on to the plank.
    expect(nextRow(l, 0, 1)).toEqual([2, 0]);
    expect(nextRow(l, 2, 0)).toBeNull();
  });

  it("goes round a superset, set by set, and skips the sets done", () => {
    // Fly and plank are superset A: fly 1, plank 1, fly 2, plank 2.
    let l = run(start("id", "u", t0, routine), { type: "addSet", i: 1 }, { type: "addSet", i: 2 });
    expect(nextRow(l, 0, 1)).toEqual([1, 0]);
    expect(nextRow(l, 1, 0)).toEqual([2, 0]);
    expect(nextRow(l, 2, 0)).toEqual([1, 1]);
    expect(nextRow(l, 1, 1)).toEqual([2, 1]);
    expect(nextRow(l, 2, 1)).toBeNull();
    // Plank 1 done already: from fly 1 on to fly 2.
    l = run(l, { type: "toggleSet", i: 2, j: 0, now: t0 });
    expect(nextRow(l, 1, 0)).toEqual([1, 1]);
  });

  it("starts from a routine with its targets as hints", () => {
    const l = start("id", "u", t0, routine);
    expect(l.exercises.map((e) => e.sets.map((s) => s.type))).toEqual([["warmup", "normal"], ["normal"], ["normal"]]);
    expect(l.exercises[0].sets[0].weightG).toBeNull();
  });

  it("ticks a set with the hint's values and starts the rest", () => {
    let l = start("id", "u", t0, routine);
    l = run(l, { type: "toggleSet", i: 0, j: 0, now: t0 + 1000 });
    expect(l.exercises[0].sets[0]).toMatchObject({ done: true, weightG: 40000, reps: 10 });
    expect(l.rest).toEqual({ endsAt: t0 + 1000 + 90_000, totalS: 90 });
    // Last time's set wins over the target.
    l = run(l, { type: "previous", previous: { bench: [[{ type: "warmup", weightG: 40000, reps: 10, rpe: null, durationS: null, distanceM: null }, { type: "normal", weightG: 85000, reps: 6, rpe: 80, durationS: null, distanceM: null }]] }, bests: {} });
    l = run(l, { type: "updateSet", i: 0, j: 1, patch: { reps: 7 } }, { type: "toggleSet", i: 0, j: 1, now: t0 });
    expect(l.exercises[0].sets[1]).toMatchObject({ done: true, weightG: 85000, reps: 7 });
    // Unticking keeps the values.
    l = run(l, { type: "toggleSet", i: 0, j: 1, now: t0 });
    expect(l.exercises[0].sets[1]).toMatchObject({ done: false, weightG: 85000 });
  });

  it("offers the set before again when neither last time nor the routine says, of the same type only", () => {
    const l = run(
      start("id", "u", t0),
      { type: "addExercises", exercises: [bench] },
      { type: "updateSet", i: 0, j: 0, patch: { weightG: 100000, reps: 5 } },
      { type: "addSet", i: 0 },
      { type: "addSet", i: 0 },
      { type: "updateSet", i: 0, j: 2, patch: { type: "warmup" } },
    );
    expect(hint(l, 0, 1)).toMatchObject({ weightG: 100000, reps: 5 });
    expect(hint(l, 0, 2).weightG).toBeUndefined();
    expect(run(l, { type: "toggleSet", i: 0, j: 1, now: t0 }).exercises[0].sets[1]).toMatchObject({ done: true, weightG: 100000, reps: 5 });
    expect(run(l, { type: "toggleSet", i: 0, j: 2, now: t0 }).exercises[0].sets[2].done).toBe(false);
  });

  it("matches last time's sets by type, not position: a warm-up never fills a working set", () => {
    const working = { type: "normal" as const, weightG: 80000, repsMin: 5, repsMax: 5 };
    const r: Routine = { ...routine, exercises: [{ ...routine.exercises[0], sets: [working, working] }] };
    const set = (type: "warmup" | "normal", weightG: number, reps: number) => ({ type, weightG, reps, rpe: null, durationS: null, distanceM: null });
    let l = run(start("id", "u", t0, r), {
      type: "previous",
      previous: { bench: [[set("warmup", 41250, 8), set("normal", 82500, 5)]] },
      bests: { bench: { e1rm: 96250, weight: 82500, set_volume: 412500, session_volume: 412500, reps: 5 } },
    });
    // Working set 1 is last time's working set 1; working set 2 had none, so the routine's target.
    expect(previousSet(l, 0, 0)).toEqual(set("normal", 82500, 5));
    expect(previousSet(l, 0, 1)).toBeUndefined();
    expect(hint(l, 0, 1)).toMatchObject({ weightG: 80000, reps: 5 });
    l = run(l, { type: "toggleSet", i: 0, j: 0, now: t0 });
    expect(l.exercises[0].sets[0]).toMatchObject({ done: true, weightG: 82500, reps: 5 });
    expect(recordsOf(l, 0)).toEqual([]);
    // Set 2 turned into a warm-up takes last time's warm-up.
    l = run(l, { type: "updateSet", i: 0, j: 1, patch: { type: "warmup" } });
    expect(previousSet(l, 0, 1)).toEqual(set("warmup", 41250, 8));
  });

  it("matches an exercise's n-th card to its n-th time last time, else its first", () => {
    const set = (weightG: number) => ({ type: "normal" as const, weightG, reps: 5, rpe: null, durationS: null, distanceM: null });
    let l = run(
      start("id", "u", t0),
      { type: "addExercises", exercises: [bench, fly, bench, bench] },
      { type: "previous", previous: { bench: [[set(100000)], [set(80000)]] }, bests: {} },
    );
    expect([0, 2, 3].map((i) => previousSet(l, i, 0)?.weightG)).toEqual([100000, 80000, 100000]);
    // The order counts, not the card: moved first, the second card takes last time's first sets.
    l = run(l, { type: "moveExercise", i: 2, by: -1 }, { type: "moveExercise", i: 1, by: -1 });
    expect(l.exercises.map((e) => e.key)).toEqual([2, 0, 1, 3]);
    expect(previousSet(l, 0, 0)?.weightG).toBe(100000);
    l = run(l, { type: "toggleSet", i: 1, j: 0, now: t0 });
    expect(l.exercises[1].sets[0]).toMatchObject({ done: true, weightG: 80000 });
  });

  it("drops an answer of the old flat shape, as a service worker may still serve it", () => {
    const flat = { bench: [{ type: "normal", weightG: 85000, reps: 6, rpe: null, durationS: null, distanceM: null }] };
    const bad = { fly: [[null]], plank: "x", row: [{}] };
    const set = { type: "normal" as const, weightG: 90000, reps: 5, rpe: null, durationS: null, distanceM: null };
    const l = run(start("id", "u", t0, routine), { type: "previous", previous: { ...flat, ...bad, dip: [[set]] } as never, bests: {} });
    expect(l.lastTime).toEqual({ dip: [[set]] });
    expect(previousSet(l, 0, 1)).toBeUndefined();
    expect(hint(l, 0, 1)).toMatchObject({ weightG: 80000 });
    // Read back from storage, a bad shape still shows nothing rather than throwing.
    expect(previousSet({ ...l, lastTime: flat as never }, 0, 1)).toBeUndefined();
  });

  it("shows no previous for a live workout stored before it was kept per time", () => {
    const old = { ...start("id", "u", t0, routine), previous: { bench: [{ type: "normal", weightG: 85000, reps: 6 }] } } as Live;
    expect(previousSet(old, 0, 1)).toBeUndefined();
    expect(hint(old, 0, 1)).toMatchObject({ weightG: 80000 });
  });

  it("matches the routine's targets by type, not position, once a set is removed or retyped", () => {
    const r: Routine = {
      ...routine,
      exercises: [{ ...routine.exercises[0], sets: [routine.exercises[0].sets[0], { type: "normal", weightG: 80000, repsMin: 5, repsMax: 5 }] }],
    };
    const bests = { bench: { e1rm: 93333, weight: 80000, set_volume: 400000, session_volume: 400000, reps: 5 } };
    const fresh = () => run(start("id", "u", t0, r), { type: "previous", previous: {}, bests });
    // The warm-up removed: the working set left keeps its 80×5, not the warm-up's 40×10.
    let l = run(fresh(), { type: "removeSet", i: 0, j: 0 }, { type: "toggleSet", i: 0, j: 0, now: t0 });
    expect(l.exercises[0].sets[0]).toMatchObject({ type: "normal", done: true, weightG: 80000, reps: 5 });
    expect(recordsOf(l, 0)).toEqual([]);
    // The warm-up turned into a working set: it is working set 1, so it takes working set 1's target.
    l = run(fresh(), { type: "updateSet", i: 0, j: 0, patch: { type: "normal" } }, { type: "toggleSet", i: 0, j: 0, now: t0 });
    expect(l.exercises[0].sets[0]).toMatchObject({ type: "normal", done: true, weightG: 80000, reps: 5 });
    expect(recordsOf(l, 0)).toEqual([]);
  });

  it("badges the done sets that beat a best, never a first time", () => {
    let l = run(start("id", "u", t0), { type: "addExercises", exercises: [bench, plank] });
    l = run(
      l,
      { type: "previous", previous: {}, bests: { bench: { e1rm: 116667, weight: 100000, set_volume: 500000, session_volume: 500000, reps: 5 } } },
      { type: "updateSet", i: 0, j: 0, patch: { weightG: 100000, reps: 6 } },
      { type: "toggleSet", i: 0, j: 0, now: t0 },
      { type: "addSet", i: 0 },
      { type: "updateSet", i: 0, j: 1, patch: { weightG: 110000, reps: 3 } },
      { type: "updateSet", i: 1, j: 0, patch: { durationS: 60 } },
      { type: "toggleSet", i: 1, j: 0, now: t0 },
    );
    // Set 2 isn't ticked yet: only set 1 counts.
    expect(recordsOf(l, 0)).toEqual([
      { kind: "e1rm", value: 120000, previous: 116667, set: 0 },
      { kind: "set_volume", value: 600000, previous: 500000, set: 0 },
      { kind: "session_volume", value: 600000, previous: 500000, set: -1 },
      { kind: "reps", value: 6, previous: 5, set: 0 },
    ]);
    l = run(l, { type: "toggleSet", i: 0, j: 1, now: t0 });
    expect(recordsOf(l, 0).map((r) => `${r.kind}@${r.set}`)).toEqual(["e1rm@1", "weight@1", "set_volume@0", "session_volume@-1", "reps@0"]);
    expect(recordsOf(l, 1)).toEqual([]); // the plank was never done
  });

  it("edits a saved workout: same times, title and routine, no rest, no badges", () => {
    const set = { type: "normal" as const, weightG: 100000, reps: 5, rpe: null, durationS: null, distanceM: null };
    let l = editing(
      {
        id: "w1",
        title: "Push",
        notes: "felt good",
        routineId: "r1",
        startedAt: "2026-11-20T18:00:00Z",
        endedAt: "2026-11-20T19:00:00Z",
        volumeG: 500000,
        visibility: "private",
        kudos: 0,
        comments: 0,
        kudoed: false,
        exercises: [{ exerciseId: "bench", notes: "", exercise: bench, sets: [set] }],
        records: [],
      },
      "u",
    );
    l = run(l, { type: "previous", previous: {}, bests: { bench: { weight: 90000 } } }, { type: "addSet", i: 0 });
    l = run(l, { type: "updateSet", i: 0, j: 1, patch: { weightG: 105000, reps: 3 } }, { type: "toggleSet", i: 0, j: 1, now: t0 });
    expect(l.rest).toBeUndefined();
    expect(recordsOf(l, 0)).toEqual([]);
    expect(elapsedS(l, t0)).toBe(3600);
    const w = toWorkout(l, l.edit!.title, l.edit!.notes, l.edit!.visibility, l.edit!.endedAt);
    expect(w).toMatchObject({ title: "Push", notes: "felt good", visibility: "private", routineId: "r1", startedAt: "2026-11-20T18:00:00.000Z", endedAt: "2026-11-20T19:00:00.000Z" });
    expect(w.exercises[0].sets.map((s) => s.weightG)).toEqual([100000, 105000]);
  });

  it("won't tick a set missing a value with no hint", () => {
    const l = run(start("id", "u", t0), { type: "addExercises", exercises: [bench] }, { type: "toggleSet", i: 0, j: 0, now: t0 });
    expect(l.exercises[0].sets[0].done).toBe(false);
  });

  it("rests after the last exercise of a superset only, and not when rest is off", () => {
    let l = start("id", "u", t0, routine);
    l = run(l, { type: "toggleSet", i: 1, j: 0, now: t0 });
    expect(l.rest).toBeUndefined();
    l = run(l, { type: "toggleSet", i: 2, j: 0, now: t0 });
    expect(l.rest).toBeUndefined(); // plank's rest is 0
  });

  it("adjusts and ends the rest", () => {
    let l = run(start("id", "u", t0, routine), { type: "toggleSet", i: 0, j: 0, now: t0 });
    l = run(l, { type: "restAdjust", by: 15, now: t0 });
    expect(l.rest).toEqual({ endsAt: t0 + 105_000, totalS: 105 });
    l = run(l, { type: "restAdjust", by: -15, now: t0 + 100_000 });
    expect(l.rest).toBeUndefined();
  });

  it("edits exercises: add, swap, move, superset, remove", () => {
    let l = run(start("id", "u", t0), { type: "addExercises", exercises: [bench, fly, plank] });
    expect(l.exercises.map((e) => e.key)).toEqual([0, 1, 2]);
    l = run(l, { type: "updateSet", i: 0, j: 0, patch: { weightG: 1, type: "drop" } }, { type: "swapExercise", i: 0, exercise: fly });
    expect(l.exercises[0].exercise.id).toBe("fly");
    expect(l.exercises[0].sets[0]).toMatchObject({ type: "drop", weightG: null });
    l = run(l, { type: "superset", i: 1 });
    expect(l.exercises.map((e) => e.superset ?? "-").join("")).toBe("-AA");
    l = run(l, { type: "moveExercise", i: 2, by: -1 }, { type: "removeExercise", i: 0 });
    expect(l.exercises.map((e) => e.exercise.id)).toEqual(["plank", "fly"]);
  });

  it("counts the bodyweight in bodyweight exercises' volume, as the server does", () => {
    const dips = ex("dips", "weighted_bodyweight"), chin = ex("chin", "assisted_bodyweight");
    const l = run(
      start("id", "u", t0),
      { type: "addExercises", exercises: [dips, chin] },
      { type: "updateSet", i: 0, j: 0, patch: { weightG: 10000, reps: 8 } },
      { type: "toggleSet", i: 0, j: 0, now: t0 },
      { type: "updateSet", i: 1, j: 0, patch: { weightG: 30000, reps: 6 } },
      { type: "toggleSet", i: 1, j: 0, now: t0 },
    );
    expect(volumeOf(l)).toBe(10000 * 8);
    expect(volumeOf(l, 80000)).toBe(90000 * 8 + 50000 * 6);
    expect(volumeOf(l, 20000)).toBe(30000 * 8); // more assistance than bodyweight moves nothing
  });

  it("builds the workout from the done sets and counts volume", () => {
    let l = start("id", "u", t0, routine);
    l = run(
      l,
      { type: "toggleSet", i: 0, j: 0, now: t0 },
      { type: "updateSet", i: 0, j: 1, patch: { weightG: 102058, reps: 5, rpe: 8.5 } },
      { type: "toggleSet", i: 0, j: 1, now: t0 },
      { type: "toggleSet", i: 2, j: 0, now: t0 },
    );
    expect(volumeOf(l)).toBe(102058 * 5);
    expect(doneSets(l)).toBe(3);
    const w = toWorkout(l, "Push", "", "", t0 + 3_600_000);
    expect(w.routineId).toBe("r1");
    expect(w.endedAt).toBe(new Date(t0 + 3_600_000).toISOString());
    // fly has no done set: left out, and plank's superset of one is no superset.
    expect(w.exercises.map((e) => [e.exerciseId, e.superset, e.sets.length])).toEqual([["bench", undefined, 2], ["plank", undefined, 1]]);
    expect(w.exercises[0].sets[1]).toEqual({ type: "normal", weightG: 102058, reps: 5, rpe: 8.5, durationS: null, distanceM: null });
  });

  it("updates the routine's weights or sets", () => {
    let l = start("id", "u", t0, routine);
    l = run(
      l,
      { type: "updateSet", i: 0, j: 0, patch: { weightG: 50000 } },
      { type: "toggleSet", i: 0, j: 0, now: t0 },
      { type: "updateSet", i: 0, j: 1, patch: { weightG: 90000 } },
      { type: "toggleSet", i: 0, j: 1, now: t0 },
      { type: "addSet", i: 0 },
    );
    expect(updatedRoutine(l, "keep")).toBeNull();
    const w = updatedRoutine(l, "weights")!;
    expect(w.folderId).toBe("f1");
    // The warm-up keeps its target; the working set takes today's weight; structure unchanged.
    expect(w.exercises[0].sets).toEqual([routine.exercises[0].sets[0], { ...routine.exercises[0].sets[1], weightG: 90000 }]);
    expect(w.exercises).toHaveLength(3);
    const s = updatedRoutine(l, "sets")!;
    expect(s.exercises).toHaveLength(1);
    expect(s.exercises[0]).toMatchObject({ exerciseId: "bench", restS: 90 });
    expect(s.exercises[0].sets[1]).toEqual({ type: "normal", weightG: 90000, repsMin: 8, repsMax: 8, durationS: null, distanceM: null });
  });
  it("copies working weights onto the routine set of the same type and rank, after a set was removed", () => {
    const working = routine.exercises[0].sets[1];
    const r: Routine = { ...routine, exercises: [{ ...routine.exercises[0], sets: [routine.exercises[0].sets[0], working, working] }] };
    const l = run(
      start("id", "u", t0, r),
      { type: "removeSet", i: 0, j: 0 },
      { type: "updateSet", i: 0, j: 0, patch: { weightG: 85000 } },
      { type: "toggleSet", i: 0, j: 0, now: t0 },
      { type: "updateSet", i: 0, j: 1, patch: { weightG: 90000 } },
      { type: "toggleSet", i: 0, j: 1, now: t0 },
    );
    expect(updatedRoutine(l, "weights")!.exercises[0].sets).toEqual([r.exercises[0].sets[0], { ...working, weightG: 85000 }, { ...working, weightG: 90000 }]);
  });
});

describe("ulid", () => {
  it("makes a sortable ULID the server accepts", () => {
    const a = ulid(t0), b = ulid(t0 + 1);
    expect(a).toMatch(/^[0-9A-HJKMNP-TV-Z]{26}$/);
    expect(a.slice(0, 10) < b.slice(0, 10)).toBe(true);
    expect(ulid(t0)).not.toBe(a);
  });
});
