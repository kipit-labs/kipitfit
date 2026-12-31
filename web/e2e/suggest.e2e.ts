import type { Page } from "@playwright/test";

import { ulid } from "../src/features/live/ulid";
import { expect, navTo, tab, test } from "./fixtures";

/** A routine of two sets of 5 to 8 squats, done once a day for each list of sets, oldest first. */
async function trained(page: Page, ...days: [weightG: number, reps: number][][]) {
  const exs: { id: string; name: string }[] = await (await page.request.get("/api/exercises")).json();
  const squat = exs.find((e) => e.name === "Barbell Squat")!.id;
  const target = { type: "normal", repsMin: 5, repsMax: 8 };
  const made = await page.request.post("/api/routines", { data: { name: "Leg day", exercises: [{ exerciseId: squat, restS: 0, sets: [target, target] }] } });
  expect(made.ok()).toBe(true);
  const routineId = (await made.json()).id;
  for (const [i, sets] of days.entries()) {
    const at = Date.now() - (days.length - i) * 86_400_000;
    const saved = await page.request.put(`/api/workouts/${ulid(at)}`, {
      data: {
        title: "Leg day",
        routineId,
        startedAt: new Date(at).toISOString(),
        endedAt: new Date(at + 3600_000).toISOString(),
        exercises: [{ exerciseId: squat, sets: sets.map(([weightG, reps]) => ({ type: "normal", weightG, reps })) }],
      },
    });
    expect(saved.ok()).toBe(true);
  }
  await page.goto("/workout");
  return squat;
}

const discard = async (page: Page) => {
  await page.getByRole("button", { name: "Discard workout" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Discard" }).click();
};

test("the workout suggests the next weight, and logs only what is lifted", async ({ page, account: _ }) => {
  await trained(page, [[100_000, 8], [100_000, 8]]);
  await page.getByRole("button", { name: "Start routine" }).click();
  await expect(page.getByText("Try 102.5 kg. All sets hit 8 last time.")).toBeVisible();
  const sets = page.getByRole("table", { name: "Barbell Squat" });
  // Left alone, it changes nothing: the fields are empty over last time's weight.
  await expect(sets.getByLabel("Weight, set 1")).toHaveValue("");
  await expect(sets.getByLabel("Weight, set 1")).toHaveAttribute("placeholder", "100");

  await page.getByRole("button", { name: "Use 102.5 kg" }).click();
  await expect(sets.getByLabel("Weight, set 1")).toHaveValue("102.5");
  await expect(sets.getByLabel("Weight, set 2")).toHaveValue("102.5");
  await expect(sets.getByRole("button", { name: "Set 1 done" })).toHaveAttribute("aria-pressed", "false");
  await expect(sets.getByText(/^PR/)).toHaveCount(0);

  // One set lifted, short of the top: the one that wasn't lifted isn't saved.
  await sets.getByLabel("Reps, set 1").fill("6");
  await sets.getByRole("button", { name: "Set 1 done" }).click();
  await expect(sets.getByText(/^PR/).first()).toBeVisible();
  await page.getByRole("button", { name: "Finish" }).click();
  await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();
  await expect(page.getByText("Workout saved")).toBeVisible();
  const { workouts } = await (await page.request.get("/api/workouts")).json();
  expect(workouts[0].exercises[0].sets).toMatchObject([{ weightG: 102_500, reps: 6 }]);
  expect(workouts[0].exercises[0].sets).toHaveLength(1);

  await page.getByRole("button", { name: "Start routine" }).click();
  await expect(page.getByText("Stay at 102.5 kg. Not every set hit 8 last time.")).toBeVisible();
});

test("two sessions in a row under the range take a step off", async ({ page, account: _ }) => {
  await trained(page, [[100_000, 5], [100_000, 4]], [[100_000, 4], [100_000, 4]]);
  await page.getByRole("button", { name: "Start routine" }).click();
  await expect(page.getByText("Try 97.5 kg. Under 5 reps twice in a row at 100 kg.")).toBeVisible();
});

test("the step is each exercise's, and suggestions turn off", async ({ page, account: _ }) => {
  const squat = await trained(page, [[100_000, 8], [100_000, 8]]);
  await page.getByRole("button", { name: "Start routine" }).click();
  await expect(page.getByText(/^Try 102.5 kg/)).toBeVisible();
  // From the workout to the exercise, and back: the workout under way takes the new step.
  await page.getByRole("link", { name: "Barbell Squat" }).click();
  const step = page.getByRole("combobox", { name: "Weight step" });
  await expect(step).toHaveText("Usual (2.5 kg)");
  await step.click();
  await page.getByRole("option", { name: "5 kg", exact: true }).click();
  await expect(step).toHaveText("5 kg");
  await page.goto(`/exercises/${squat}`);
  await expect(step).toHaveText("5 kg");
  await page.goto("/live");
  await expect(page.getByText(/^Try 105 kg/)).toBeVisible();
  await discard(page);

  await navTo(page, "Training");
  const on = page.getByRole("switch", { name: "Suggest the next weight" });
  await expect(on).toBeChecked();
  await on.click();
  await expect(on).not.toBeChecked();
  await page.reload();
  await expect(on).not.toBeChecked();
  await tab(page, "Workout").click();
  await page.getByRole("button", { name: "Start routine" }).click();
  await expect(page.getByRole("table", { name: "Barbell Squat" }).getByText("100 × 8").first()).toBeVisible();
  await expect(page.getByText(/^Try /)).toHaveCount(0);
});

test("the suggestion speaks French, in pounds too", async ({ page, account: _ }) => {
  await trained(page, [[102_058, 8], [102_058, 8]]);
  expect((await page.request.patch("/api/me", { data: { language: "fr", unit: "lb" } })).ok()).toBe(true);
  await page.goto("/workout");
  await page.getByRole("button", { name: "Démarrer la routine" }).click();
  await expect(page.getByText("Essayez 230 lb. Toutes les séries ont atteint 8 la dernière fois.")).toBeVisible();
  await page.getByRole("button", { name: "Utiliser 230 lb" }).click();
  await expect(page.getByLabel("Poids, série 1")).toHaveValue("230");
});

test("the next weight is there with no signal", async ({ page, context, account: _ }) => {
  await page.evaluate(() => navigator.serviceWorker.ready);
  await trained(page, [[100_000, 8], [100_000, 8]]);
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true);
  const kept = () => page.evaluate(async () => (await (await caches.open("api")).keys()).map((r) => new URL(r.url).pathname));
  await expect.poll(kept).toEqual(expect.arrayContaining(["/api/recent", "/api/routines"]));

  await context.setOffline(true);
  await page.reload();
  await page.getByRole("button", { name: "Start routine" }).click();
  await expect(page.getByText(/^Try 102.5 kg/)).toBeVisible();
  // A dead battery later, still there.
  await page.reload();
  await expect(page.getByText(/^Try 102.5 kg/)).toBeVisible();
});
