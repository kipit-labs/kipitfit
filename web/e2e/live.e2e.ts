import { addExercise, expect, tab, test } from "./fixtures";

test("the live workout says what a set lacks, repeats the last one, and keeps rest and notes at hand", async ({ page, account: _ }) => {
  await tab(page, "Workout").click();
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await addExercise(page, "Pullups", "Lats");
  const squat = page.getByRole("table", { name: "Barbell Squat" });
  const pullups = page.getByRole("table", { name: "Pullups" });

  // Ticked empty, a set isn't done: its first missing value takes the focus.
  await squat.getByRole("button", { name: "Set 1 done" }).click();
  await expect(squat.getByLabel("Weight, set 1")).toBeFocused();
  await page.keyboard.type("100");
  await squat.getByRole("button", { name: "Set 1 done" }).click();
  await expect(squat.getByLabel("Reps, set 1")).toBeFocused();
  await expect(squat.getByRole("button", { name: "Set 1 done" })).toHaveAttribute("aria-pressed", "false");
  await page.keyboard.type("5");

  // Tapping a value then typing replaces it.
  const weight = squat.getByLabel("Weight, set 1");
  await weight.click();
  await expect.poll(() => weight.evaluate((f: HTMLInputElement) => f.value.slice(f.selectionStart!, f.selectionEnd!))).toBe("100");
  await page.keyboard.type("80");
  await expect(squat.getByLabel("Weight, set 1")).toHaveValue("80");

  // One more set offers the same again: a tick logs it.
  await page.getByRole("button", { name: "Add set" }).first().click();
  await expect(squat.getByLabel("Weight, set 2")).toHaveAttribute("placeholder", "80");
  await squat.getByRole("button", { name: "Set 2 done" }).click();
  await expect(squat.getByLabel("Weight, set 2")).toHaveValue("80");
  await expect(squat.getByLabel("Reps, set 2")).toHaveValue("5");
  await expect(page.getByRole("timer", { name: "Rest" })).toContainText(/1:5\d|2:00/);
  await page.getByRole("button", { name: "Skip" }).click();

  // The rest is picked on the exercise, and the next one takes it.
  await page.getByRole("combobox", { name: "Rest, Pullups" }).click();
  await page.getByRole("option", { name: "5:00" }).click();
  await expect(page.getByRole("combobox", { name: "Rest, Pullups" })).toHaveText("Rest 5:00");
  await pullups.getByLabel("Reps, set 1").fill("8");
  await pullups.getByRole("button", { name: "Set 1 done" }).click();
  await expect(page.getByRole("timer", { name: "Rest" })).toContainText(/4:5\d|5:00/);

  // Notes open from the menu, ready to type.
  await expect(page.getByLabel("Notes for this exercise")).toHaveCount(0);
  await page.getByRole("button", { name: "Options for Pullups" }).click();
  await page.getByRole("menuitem", { name: "Add a note" }).click();
  await expect(page.getByLabel("Notes for this exercise")).toBeFocused();
  await page.keyboard.type("Slow on the way down");
  await expect(page.getByLabel("Notes for this exercise")).toHaveValue("Slow on the way down");

  // Finishing counts what is left out.
  await page.getByRole("button", { name: "Finish" }).click();
  await expect(page.getByText("1 set you didn't tick is left out.")).toBeVisible();
  await page.keyboard.press("Escape");

  // An exercise with ticked sets asks before it goes.
  await page.getByRole("button", { name: "Options for Pullups" }).click();
  await page.getByRole("menuitem", { name: "Remove exercise" }).click();
  await page.getByRole("alertdialog", { name: "Remove Pullups?" }).getByRole("button", { name: "Remove" }).click();
  await expect(pullups).toHaveCount(0);

  // Elsewhere, the Workout tab leads back to it rather than to a second one.
  await tab(page, "Workout").click();
  await expect(page.getByRole("button", { name: "Start empty workout" })).toHaveCount(0);
  await page.getByRole("main").getByRole("link", { name: "Resume workout" }).click();
  await expect(squat).toBeVisible();
});
