import { addExercise, expect, test } from "./fixtures";

// Nothing pushes a page wider than the phone: no sideways scrolling.
test("pages fit the screen", async ({ page, account: _ }) => {
  for (const path of ["/workout", "/routines/new", "/exercises", "/history", "/progress", "/feed", "/me"]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    const [scroll, inner] = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
    expect(scroll, `${path} is ${scroll}px wide on a ${inner}px screen`).toBeLessThanOrEqual(inner);
  }
});

// The bottom holds the tabs and, during a workout, the rest timer: a toast must not cover them.
test("toasts leave the tab bar uncovered", async ({ page, account: _ }) => {
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByLabel("Weight, set 1").fill("100");
  await page.getByLabel("Reps, set 1").fill("5");
  await page.getByRole("button", { name: "Set 1 done" }).click();
  await page.getByRole("button", { name: "Finish" }).click();
  await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();

  const toast = page.getByRole("region", { name: /^Notifications/ }).getByRole("listitem").filter({ hasText: "Workout saved" });
  await expect(toast).toBeVisible();
  const t = (await toast.boundingBox())!;
  const nav = (await page.getByRole("navigation").boundingBox())!;
  expect(t.y + t.height <= nav.y || t.y >= nav.y + nav.height, `toast ${JSON.stringify(t)} over the tabs ${JSON.stringify(nav)}`).toBe(true);
});
