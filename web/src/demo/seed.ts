// The demo's made-up training, entered through the app's own requests: the server checks it as it does anyone's. Ana,
// Léa and Tomás are the home page's.
import i18n from "@/i18n";
import { ulid } from "@/features/live/ulid";
import type { LoggedSet, WorkoutBody } from "@/features/live/model";
import { api, request, type ProgramRef, type Routine, type RoutineSet } from "@/lib/api";

const post = <T>(path: string, body: unknown) => request<T>(path, { method: "POST", body: JSON.stringify(body) });

const weeks = 26;
/** The program's weeks, and how many of them are done. */
const programWeeks = 8;
const programDone = 5;

/** An exercise of a routine: its weight goes from one to the other over the weeks, stepG at a time. */
type Plan = { name: string; from: number; to: number; stepG?: number; reps: [number, number]; sets?: number; restS?: number; superset?: string; warmups?: boolean; drop?: boolean };

const kg = (n: number) => n * 1000;

const push: Plan[] = [
  { name: "Barbell Bench Press - Medium Grip", from: 85, to: 102.5, reps: [4, 6], restS: 180, warmups: true },
  { name: "Standing Military Press", from: 47.5, to: 57.5, reps: [6, 8] },
  { name: "Side Lateral Raise", from: 7.5, to: 12.5, reps: [12, 15], restS: 90, superset: "A" },
  { name: "Triceps Pushdown", from: 20, to: 32.5, reps: [10, 12], restS: 90, superset: "A", drop: true },
];
const pull: Plan[] = [
  { name: "Bent Over Barbell Row", from: 60, to: 77.5, reps: [6, 8], restS: 150, warmups: true },
  { name: "Weighted Pull Ups", from: 0, to: 12.5, reps: [6, 8] },
  { name: "Seated Cable Rows", from: 45, to: 60, reps: [10, 12], restS: 90 },
  { name: "Barbell Curl", from: 25, to: 32.5, reps: [8, 12], restS: 90 },
];
const legs: Plan[] = [
  { name: "Barbell Squat", from: 95, to: 122.5, reps: [4, 6], restS: 180, warmups: true },
  { name: "Romanian Deadlift", from: 75, to: 100, reps: [8, 10], restS: 150 },
  { name: "Lying Leg Curls", from: 30, to: 42.5, reps: [10, 12], restS: 90 },
  { name: "Standing Calf Raises", from: 50, to: 75, stepG: 5000, reps: [12, 15], restS: 60 },
];
const core: Plan[] = [
  { name: "Dumbbell Bicep Curl", from: 10, to: 15, reps: [10, 12], restS: 60 },
  { name: "Rope Crunch", from: 25, to: 40, reps: [12, 15], restS: 60 },
  { name: "Plank", from: 45, to: 75, reps: [0, 0], restS: 60 },
];

const blank = { weightG: null, reps: null, rpe: null, durationS: null, distanceM: null };

/** The plan's sets n weeks into the weeks: the reps climb to their top, then the weight goes up and they start over. */
function logged(p: Plan, n: number): LoggedSet[] {
  const count = p.sets ?? 3;
  if (p.name === "Plank") return Array.from({ length: count }, () => ({ ...blank, type: "normal", durationS: p.from + Math.round(((p.to - p.from) * n) / (weeks - 1) / 5) * 5 }));
  const stepG = p.stepG ?? 2500;
  const steps = (kg(p.to) - kg(p.from)) / stepG + 1;
  const at = ((n + 1) * steps) / weeks;
  const step = Math.ceil(at) - 1;
  const weightG = kg(p.from) + step * stepG;
  const [low, top] = p.reps;
  const reached = low + Math.round((top - low) * (at - step));
  const sets: LoggedSet[] = Array.from({ length: count }, (_, i) => ({ ...blank, type: "normal", weightG, reps: reached === top ? top : Math.max(low, reached - (i === count - 1 ? 1 : 0)), rpe: i === count - 1 ? 9 : null }));
  if (p.warmups) sets.unshift({ ...blank, type: "warmup", weightG: 20000, reps: 10 }, { ...blank, type: "warmup", weightG: Math.round((weightG * 0.6) / 5000) * 5000, reps: 5 });
  if (p.drop) sets.push({ ...blank, type: "drop", weightG: Math.round((weightG * 0.7) / 2500) * 2500, reps: top });
  return sets;
}

function targets(p: Plan): RoutineSet[] {
  if (p.name === "Plank") return Array.from({ length: 3 }, () => ({ type: "normal", durationS: p.to }));
  const [repsMin, repsMax] = p.reps;
  return [
    ...(p.warmups ? [{ type: "warmup", repsMin: 10, repsMax: 10 } as const, { type: "warmup", repsMin: 5, repsMax: 5 } as const] : []),
    ...Array.from({ length: p.sets ?? 3 }, () => ({ type: "normal", weightG: kg(p.to), repsMin, repsMax }) as const),
    ...(p.drop ? [{ type: "drop", repsMin: repsMax, repsMax } as const] : []),
  ];
}

/** An account's sign-in, made up on each visit for one that goes with the tab: no one could use it. */
const password = crypto.randomUUID();

export async function seed() {
  const fr = i18n.language === "fr";
  const say = (en: string, french: string) => (fr ? french : en);
  const now = new Date();

  await post("/auth/setup", { setupToken: "demo", email: "ana@example.com", name: "Ana", password });
  const language = JSON.stringify({ language: i18n.language });
  await request("/me", { method: "PATCH", body: language });
  const me = (await api.authState()).user!;
  const library = new Map((await api.exercises()).map((e) => [e.name, e.id]));
  const id = (name: string) => {
    const found = library.get(name);
    if (!found) throw new Error(`no exercise ${name}`);
    return found;
  };

  /** Saves a workout of so many days ago; one of today is over already, whatever the time. */
  const log = async (w: { title: string; ago: number; at: [number, number]; minutes: number; exercises: WorkoutBody["exercises"]; notes?: string; routineId?: string; program?: ProgramRef }) => {
    const day = (h: number, m: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - w.ago, h, m).getTime();
    const start = Math.max(day(0, 0), Math.min(day(...w.at), now.getTime() - w.minutes * 60_000));
    const end = Math.min(start + w.minutes * 60_000, now.getTime());
    const { title, notes = "", exercises, routineId, program } = w;
    return api.putWorkout(ulid(start), { title, notes, exercises, routineId, program, visibility: "", startedAt: new Date(start).toISOString(), endedAt: new Date(end).toISOString() });
  };
  const done = (plan: Plan[], n: number) => plan.map((p) => ({ exerciseId: id(p.name), superset: p.superset, notes: "", sets: logged(p, n) }));

  // Bodyweight first: a weighted pull-up's records count it.
  const measure = (kind: Parameters<typeof api.addMeasurement>[0]["kind"], value: number, ago: number) =>
    api.addMeasurement({ kind, value: Math.round(value), measuredAt: new Date(now.getTime() - ago * 86_400_000).toISOString() });
  for (let n = 0; n < weeks; n++) await measure("weight", Math.round((71_400 + n * 130 + ((n * 37) % 7) * 150) / 500) * 500, (weeks - 1 - n) * 7);
  for (let n = 0; n < 7; n++) {
    const ago = (6 - n) * 28;
    for (const [kind, from, by] of [["body_fat", 184, -4], ["chest", 985, 6], ["waist", 822, -4], ["arm_l", 342, 3], ["arm_r", 346, 3], ["thigh_l", 561, 4], ["thigh_r", 564, 4]] as const)
      await measure(kind, from + n * by + (n % 3), ago);
  }

  const folder = await api.createFolder("Push, pull, legs");
  const routine = (name: string, plan: Plan[], notes: string, folderId?: string): Promise<Routine> =>
    api.createRoutine({ name, notes, folderId, exercises: plan.map((p) => ({ exerciseId: id(p.name), superset: p.superset, restS: p.restS ?? 120, notes: "", sets: targets(p) })) });
  const days = [
    { plan: push, ago: 5, minutes: 64, routine: await routine(i18n.t("home.pushDay"), push, say("Pause the first rep on the chest.", "Marquer un arrêt sur la poitrine à la première rép."), folder.id) },
    { plan: pull, ago: 3, minutes: 58, routine: await routine(say("Pull day", "Séance tirage"), pull, "", folder.id) },
    { plan: legs, ago: 1, minutes: 67, routine: await routine(i18n.t("home.legDay"), legs, "", folder.id) },
  ];
  const short = await routine(say("Core and arms", "Gainage et bras"), core, "");
  const program = await api.createProgram({ name: say("Eight weeks to 105", "Huit semaines vers 105"), weeks: programWeeks, routines: days.map((d) => d.routine.id) });
  await api.startProgram(program.id);

  for (let n = 0; n < weeks; n++) {
    const back = (weeks - 1 - n) * 7;
    const week = programDone - 1 - (weeks - 1 - n);
    for (const [day, d] of days.entries()) {
      // A holiday, and a day missed now and then before the program.
      if (week < 0 && (n === 11 || (n * 3 + day) % 8 === 0)) continue;
      await log({
        title: d.routine.name, ago: back + d.ago, at: [18, 10 + ((n * 7) % 25)], minutes: d.minutes + ((n * 5 + day) % 9) - 4, exercises: done(d.plan, n),
        routineId: d.routine.id, program: week < 0 ? undefined : { id: program.id, week, day },
        notes: n === weeks - 1 && day === 0 ? say("Moved well. 105 next week.", "Ça bouge bien. 105 la semaine prochaine.") : n % 9 === 4 && day === 2 ? say("Slept badly, longer rests.", "Mal dormi, repos plus longs.") : undefined,
      });
    }
    // Today's too, so that this week and this month have something in them on their first day.
    if (n % 4 !== 1 || !back) if (n !== 11) await log({ title: short.name, ago: back, at: [7, 20], minutes: 32, exercises: done(core, n), routineId: short.id });
    if (n % 3 === 0) await log({ title: say("Easy run", "Footing"), ago: back + 2, at: [12, 15], minutes: 34, exercises: [{ exerciseId: id("Running, Treadmill"), notes: "", sets: [{ ...blank, type: "normal", distanceM: 4800 + n * 40, durationS: 1860 }] }] });
  }

  // Ana's friends: each joins by an invite, as anyone does. Open to all while they aren't friends yet, for their kudos.
  await api.updateMe({ visibility: "public" });
  const friends = [
    { name: "Léa", email: "lea@example.com", comment: i18n.t("home.friends.comment.lea"), ago: [2, 4, 9, 11], title: say("Upper body", "Haut du corps"), minutes: 55, plan: [
      { name: "Barbell Bench Press - Medium Grip", from: 40, to: 55, reps: [6, 8] }, { name: "Seated Cable Rows", from: 35, to: 47.5, reps: [8, 12] }, { name: "Side Lateral Raise", from: 5, to: 7.5, reps: [12, 15] }, { name: "Triceps Pushdown", from: 15, to: 22.5, reps: [10, 12] },
    ] as Plan[] },
    { name: "Tomás", email: "tomas@example.com", comment: i18n.t("home.friends.comment.tomas"), ago: [1, 6, 8, 13], title: i18n.t("home.legDay"), minutes: 52, plan: [
      { name: "Barbell Squat", from: 70, to: 90, reps: [5, 5], sets: 5 }, { name: "Romanian Deadlift", from: 60, to: 80, reps: [8, 8] }, { name: "Lying Leg Curls", from: 27.5, to: 35, reps: [10, 12] },
    ] as Plan[] },
  ];
  const invites: { link: string }[] = [];
  for (const f of friends) invites.push(await post("/admin/invites", { email: f.email }));
  const [liked] = (await api.workouts()).workouts.filter((w) => w.routineId === days[0].routine.id);
  const people: string[] = [];
  for (const [i, f] of friends.entries()) {
    await post("/auth/logout", {});
    await post("/invites/accept", { token: new URLSearchParams(new URL(invites[i].link).hash.slice(1)).get("token"), name: f.name, password });
    await request("/me", { method: "PATCH", body: language });
    people.push((await api.authState()).user!.id);
    for (const [k, ago] of f.ago.entries()) await log({ title: f.title, ago, at: [12 + i * 6, 30], minutes: f.minutes, exercises: done(f.plan, weeks - 1 - k) });
    await request(`/social/friends/${me.id}`, { method: "PUT" });
    await request(`/workouts/${liked.id}/kudos`, { method: "PUT" });
    await post(`/workouts/${liked.id}/comments`, { body: f.comment });
  }
  await post("/auth/logout", {});
  await post("/auth/login", { email: me.email, password });
  for (const person of people) await request(`/social/friends/${person}`, { method: "PUT" });
  const feed = (await api.feed()).workouts;
  for (const w of feed.slice(1, 4)) await request(`/workouts/${w.id}/kudos`, { method: "PUT" });
  await post(`/workouts/${feed[1].id}/comments`, { body: say("Strong! Same time next week?", "Bravo ! Même heure la semaine prochaine ?") });
  await api.updateMe({ visibility: "friends" });
}
