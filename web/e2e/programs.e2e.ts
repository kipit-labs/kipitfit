import type { Page } from "@playwright/test";

import { ulid } from "../src/features/live/ulid";
import { expect, navTo, tab, test } from "./fixtures";

const day = 86_400_000;

/** Two routines, A (squats) and B (bench): their ids, and the squat's. */
async function routines(page: Page) {
  const exs: { id: string; name: string }[] = await (await page.request.get("/api/exercises")).json();
  const id = (name: string) => exs.find((e) => e.name === name)!.id;
  const make = async (name: string, exerciseId: string) => {
    const made = await page.request.post("/api/routines", { data: { name, exercises: [{ exerciseId, restS: 0, sets: [{ type: "normal", weightG: 60_000, repsMin: 5 }] }] } });
    expect(made.ok()).toBe(true);
    return (await made.json()).id as string;
  };
  const squat = id("Barbell Squat");
  return { squat, a: await make("Day A", squat), b: await make("Day B", id("Barbell Bench Press - Medium Grip")) };
}

/** A program of A then B, weeks long, followed. */
async function followed(page: Page, weeks: number) {
  const ids = await routines(page);
  const made = await page.request.post("/api/programs", { data: { name: "Base", weeks, routines: [ids.a, ids.b] } });
  expect(made.ok()).toBe(true);
  const program = (await made.json()).id as string;
  expect((await page.request.put(`/api/programs/${program}/active`)).ok()).toBe(true);
  return { ...ids, program };
}

/** Day of the program's first week done, ago days back. */
async function done(page: Page, p: { squat: string; a: string; program: string }, d: number, ago: number) {
  const at = Date.now() - ago * day;
  const saved = await page.request.put(`/api/workouts/${ulid(at)}`, {
    data: {
      title: "Day A",
      routineId: p.a,
      program: { id: p.program, week: 0, day: d },
      startedAt: new Date(at - 1800_000).toISOString(),
      endedAt: new Date(at).toISOString(),
      exercises: [{ exerciseId: p.squat, sets: [{ type: "normal", weightG: 60_000, reps: 5 }] }],
    },
  });
  expect(saved.ok()).toBe(true);
}

const card = (page: Page, title: string) => page.getByRole("region", { name: title, exact: true });

/** Starts Day A, the first routine, from its own card. */
async function startFromList(page: Page) {
  await page.getByRole("button", { name: "Start routine" }).first().click();
  await expect(page.getByRole("heading", { name: "Day A", level: 1 })).toBeVisible();
}

/** Ticks the live workout's one set and finishes it. */
async function train(page: Page) {
  await page.getByRole("button", { name: "Set 1 done" }).click();
  await page.getByRole("button", { name: "Finish" }).click();
  await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();
}

test("a program is built, followed, and says today's workout", async ({ page, account: _ }) => {
  await routines(page);
  await page.goto("/workout");
  await navTo(page, "Programs");
  await expect(page.getByText("No programs yet")).toBeVisible();
  await page.getByRole("link", { name: "New program" }).click();
  await page.getByLabel("Program name").fill("Base");
  await page.getByLabel("Weeks").fill("1");
  await page.getByRole("button", { name: "Add a workout" }).click();
  await expect(page.getByRole("combobox", { name: "Workout 1" })).toHaveText("Day A");
  await expect(page.getByRole("combobox", { name: "Workout 2" })).toHaveText("Day B");
  // B first.
  await page.getByRole("button", { name: "Move workout 2 up" }).click();
  await expect(page.getByRole("combobox", { name: "Workout 1" })).toHaveText("Day B");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("1 week · Day B, Day A")).toBeVisible();
  await page.getByRole("button", { name: "Start Base" }).click();
  await expect(page.getByRole("progressbar", { name: "0 of 2 workouts done" })).toBeVisible();

  await tab(page, "Workout").click();
  const today = card(page, "Today's workout");
  await expect(today).toContainText("Week 1 of 1, workout 1 of 2");
  await today.getByRole("button", { name: "Start Day B" }).click();
  await expect(page.getByRole("heading", { name: "Day B", level: 1 })).toBeVisible();
  await train(page);
  await expect(page.getByText("Workout saved")).toBeVisible();

  await page.goto("/workout");
  const next = card(page, "Done for today");
  await expect(next).toContainText("Next: Day A");
  await expect(next).toContainText("Week 1 of 1, workout 2 of 2");
  // Going on the same day, from the routine's own card: it is still the program's workout.
  await startFromList(page);
  await train(page);
  await page.goto("/workout");
  await expect(card(page, "Program finished")).toBeVisible();
  await page.goto("/programs");
  await expect(page.getByRole("progressbar", { name: "2 of 2 workouts done" })).toBeVisible();
});

test("a day trained late is still the next one, and another routine doesn't count", async ({ page, account: _ }) => {
  const p = await followed(page, 4);
  await done(page, p, 0, 6);
  await page.goto("/workout");
  await expect(card(page, "Today's workout")).toContainText("Week 1 of 4, workout 2 of 2");
  await expect(card(page, "Today's workout")).toContainText("Day B");
  await startFromList(page);
  await train(page);
  await expect(page.getByText("Workout saved")).toBeVisible();
  await page.goto("/workout");
  await expect(card(page, "Today's workout")).toContainText("Day B");
});

test("one program at a time, and stopping keeps the workouts", async ({ page, account: _ }) => {
  const p = await followed(page, 4);
  await done(page, p, 0, 1);
  expect((await page.request.post("/api/programs", { data: { name: "Peak", weeks: 2, routines: [p.b] } })).ok()).toBe(true);
  await page.goto("/programs");
  await expect(page.getByRole("progressbar", { name: "1 of 8 workouts done" })).toBeVisible();
  await page.getByRole("button", { name: "Start Peak" }).click();
  await page.getByRole("alertdialog", { name: "Start Peak?" }).getByRole("button", { name: "Start" }).click();
  await expect(page.getByRole("progressbar", { name: "0 of 2 workouts done" })).toBeVisible();
  await expect(page.getByRole("progressbar")).toHaveCount(1);
  await page.getByRole("button", { name: "Stop Peak" }).click();
  await page.getByRole("alertdialog", { name: "Stop Peak?" }).getByRole("button", { name: "Stop" }).click();
  await expect(page.getByRole("progressbar")).toHaveCount(0);

  await page.getByRole("link", { name: "Edit Peak" }).click();
  await expect(page.getByLabel("Program name")).toHaveValue("Peak");
  await page.getByRole("button", { name: "Delete program" }).click();
  await page.getByRole("alertdialog", { name: "Delete Peak?" }).getByRole("button", { name: "Delete" }).click();
  await expect(page.getByText("Program deleted")).toBeVisible();
  await expect(page.getByRole("link", { name: "Edit Peak" })).toHaveCount(0);

  await page.goto("/workout");
  await expect(page.getByRole("link", { name: /^Day A/ })).toBeVisible();
  await expect(card(page, "Today's workout")).toHaveCount(0);
  const { workouts } = await (await page.request.get("/api/workouts")).json();
  expect(workouts).toHaveLength(1);
});

test("the program goes on with no signal", async ({ page, context, account: _ }) => {
  await page.evaluate(() => navigator.serviceWorker.ready);
  await followed(page, 4);
  await page.goto("/workout");
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true);
  // The answers with the program and its routines: those from before it was made are kept already.
  const kept = (path: string) => page.evaluate(async (p) => (await (await caches.open("api")).match(p))?.text(), path);
  await expect.poll(() => kept("/api/programs")).toContain('"Base"');
  await expect.poll(() => kept("/api/routines")).toContain('"Day B"');

  await context.setOffline(true);
  await page.reload();
  await card(page, "Today's workout").getByRole("button", { name: "Start Day A" }).click();
  await train(page);
  // Not sent yet, and the plan has moved on, a reload later too.
  await page.goto("/workout");
  await expect(card(page, "Done for today")).toContainText("Next: Day B");

  await context.setOffline(false);
  const last = async () => (await (await page.request.get("/api/programs")).json())[0].last;
  await expect.poll(last, { timeout: 15_000 }).toMatchObject({ week: 0, day: 0 });
  await expect(card(page, "Done for today")).toContainText("Next: Day B");
});

test("programs speak French", async ({ page, account: _ }) => {
  await followed(page, 4);
  expect((await page.request.patch("/api/me", { data: { language: "fr" } })).ok()).toBe(true);
  await page.goto("/workout");
  const today = card(page, "Séance du jour");
  await expect(today).toContainText("Semaine 1 sur 4, séance 1 sur 2");
  await expect(today.getByRole("button", { name: "Démarrer Day A" })).toBeVisible();
  await today.getByRole("link", { name: "Base" }).click();
  await expect(page.getByRole("heading", { name: "Programmes", level: 1 })).toBeVisible();
  await expect(page.getByRole("progressbar", { name: "0 séances faites sur 8" })).toBeVisible();
  await page.getByRole("button", { name: "Arrêter Base" }).click();
  await expect(page.getByRole("alertdialog", { name: "Arrêter Base ?" })).toContainText("Vos séances restent.");
});

test("a workout under way comes before today's", async ({ page, account: _ }) => {
  await followed(page, 2);
  await page.goto("/workout");
  await expect(card(page, "Today's workout")).toBeVisible();
  await startFromList(page);
  await tab(page, "Workout").click();
  await expect(page.getByRole("main").getByRole("link", { name: "Resume workout" })).toBeVisible();
  await expect(card(page, "Today's workout")).toHaveCount(0);
});
