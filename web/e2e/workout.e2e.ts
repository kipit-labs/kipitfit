import { addExercise, expect, navTo, tab, test } from "./fixtures";

test("plan a routine, then train it live from start to finish", async ({ page, account: _ }) => {
  await page.getByRole("link", { name: "New routine" }).click();
  await page.getByLabel("Routine name").fill("Leg day");
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByLabel("Weight, set 1").fill("100");
  await page.getByLabel("Reps, set 1").fill("5");
  await page.getByRole("button", { name: "Add set" }).click();
  await page.getByRole("button", { name: "Save" }).click();

  const routine = page.getByRole("link", { name: /^Leg day/ });
  await expect(routine).toContainText("Barbell Squat");
  await page.getByRole("button", { name: "Start routine" }).click();

  // At the gym: log the sets the routine planned, rest between them.
  await expect(page.getByRole("heading", { name: "Leg day" })).toBeVisible();
  const sets = page.getByRole("table", { name: "Barbell Squat" });
  await sets.getByLabel("Weight, set 1").fill("100");
  await sets.getByLabel("Reps, set 1").fill("5");
  await sets.getByRole("button", { name: "Set 1 done" }).click();
  await expect(page.getByRole("timer", { name: "Rest" })).toBeVisible();
  await page.getByRole("button", { name: "Skip" }).click();
  await expect(page.getByRole("timer", { name: "Rest" })).toBeHidden();
  await sets.getByLabel("Weight, set 2").fill("100");
  await sets.getByLabel("Reps, set 2").fill("6");
  await sets.getByRole("button", { name: "Set 2 done" }).click();
  await expect(page.getByRole("definition").filter({ hasText: "1,100 kg" })).toBeVisible();

  // Leaving the screen keeps the workout going.
  await page.getByRole("button", { name: "Back to the tabs" }).click();
  await page.getByRole("link", { name: /^Leg day .* Resume$/ }).click();
  await expect(sets.getByLabel("Reps, set 2")).toHaveValue("6");

  await page.getByRole("button", { name: "Finish" }).click();
  const finish = page.getByRole("dialog", { name: "Finish workout" });
  await expect(finish.getByLabel("Title")).toHaveValue("Leg day");
  await finish.getByRole("button", { name: "Save workout" }).click();
  await expect(page.getByText("Workout saved")).toBeVisible();
  await expect(routine).toContainText("Last done today");

  await page.getByRole("link", { name: /^History/ }).click();
  await page.getByRole("link", { name: /^Leg day/ }).click();
  await expect(page.getByRole("heading", { name: "Leg day" })).toBeVisible();
  await expect(page.getByRole("listitem").filter({ hasText: "100 kg × 6" })).toBeVisible();

  await tab(page, "Stats").click();
  await expect(page.getByRole("listitem").filter({ hasText: "Quadriceps" })).toContainText("2");
});

test("a heavier set beats the record", async ({ page, account: _, phone }) => {
  for (const kg of ["100", "110"]) {
    await tab(page, "Workout").click();
    await page.getByRole("button", { name: "Start empty workout" }).click();
    await addExercise(page, "Barbell Squat", "Quadriceps");
    await page.getByLabel("Weight, set 1").fill(kg);
    await page.getByLabel("Reps, set 1").fill("5");
    await page.getByRole("button", { name: "Set 1 done" }).click();
    await page.getByRole("button", { name: "Finish" }).click();
    await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();
    await expect(page.getByText("Workout saved").first()).toBeVisible();
  }

  await navTo(page, "Exercises");
  await page.getByRole("searchbox", { name: "Search exercises" }).fill("Barbell Squat");
  await page.getByRole("link", { name: /^Barbell Squat Quadriceps/ }).click();
  // A tab on phones; from lg, beside the details.
  if (phone) await page.getByRole("tab", { name: "Records" }).click();
  await expect(page.getByRole(phone ? "tabpanel" : "region", { name: "Records" })).toContainText("110 kg");
});

test("last time's warm-up never fills a working set", async ({ page, account: _ }) => {
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  const sets = page.getByRole("table", { name: "Barbell Squat" });
  await sets.getByRole("button", { name: "Set 1: Normal" }).click();
  await page.getByRole("menuitem", { name: /Warm-up/ }).click();
  await page.getByRole("button", { name: "Add set" }).click();
  await sets.getByLabel("Weight, set W").fill("41.25");
  await sets.getByLabel("Reps, set W").fill("8");
  await sets.getByLabel("Weight, set 1").fill("80");
  await sets.getByLabel("Reps, set 1").fill("5");
  await sets.getByRole("button", { name: "Set W done" }).click();
  await page.getByRole("button", { name: "Skip" }).click();
  await sets.getByRole("button", { name: "Set 1 done" }).click();
  await page.getByRole("button", { name: "Finish" }).click();
  await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();
  await expect(page.getByText("Workout saved")).toBeVisible();

  // Next time, working set 1 starts from last time's working set, and ticking it beats no record.
  await tab(page, "Workout").click();
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await expect(sets.getByLabel("Weight, set 1")).toHaveAttribute("placeholder", "80");
  await expect(sets.getByRole("row").nth(1)).toContainText("80 × 5");
  await sets.getByRole("button", { name: "Set 1 done" }).click();
  await expect(sets.getByLabel("Weight, set 1")).toHaveValue("80");
  await expect(sets.getByLabel("Reps, set 1")).toHaveValue("5");
  await expect(sets.getByText(/^PR/)).toHaveCount(0);
});

test("an exercise done twice gets each time's sets as previous", async ({ page, account: _ }) => {
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await addExercise(page, "Barbell Squat", "Quadriceps");
  const [heavy, backOff] = [0, 1].map((n) => page.getByRole("table", { name: "Barbell Squat" }).nth(n));
  for (const [sets, kg, reps] of [[heavy, "100", "5"], [backOff, "80", "8"]] as const) {
    await sets.getByLabel("Weight, set 1").fill(kg);
    await sets.getByLabel("Reps, set 1").fill(reps);
    await sets.getByRole("button", { name: "Set 1 done" }).click();
  }
  await page.getByRole("button", { name: "Finish" }).click();
  await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();
  await expect(page.getByText("Workout saved")).toBeVisible();

  // Next time, the back-off card starts from last time's back-off sets, not the heavy ones.
  await tab(page, "Workout").click();
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await expect(heavy.getByLabel("Weight, set 1")).toHaveAttribute("placeholder", "100");
  await expect(backOff.getByLabel("Weight, set 1")).toHaveAttribute("placeholder", "80");
  await expect(backOff.getByRole("row").nth(1)).toContainText("80 × 8");
  await backOff.getByRole("button", { name: "Set 1 done" }).click();
  await expect(backOff.getByLabel("Reps, set 1")).toHaveValue("8");
});

test("a discarded workout leaves nothing behind", async ({ page, account: _ }) => {
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByRole("button", { name: "Discard workout" }).click();
  const confirm = page.getByRole("alertdialog");
  await confirm.getByRole("button", { name: /Discard/ }).click();
  await expect(page.getByRole("heading", { name: "Workout" })).toBeVisible();
  await expect(page.getByRole("link", { name: /Resume$/ })).toHaveCount(0);
  await page.getByRole("link", { name: /^History/ }).click();
  await expect(page.getByText("No workouts yet")).toBeVisible();
});

// From a keyboard, as on a spreadsheet: Enter on a set's last field ticks it and goes on to the next row, into the
// next exercise after the last set. From lg, the rail beside the exercises goes to one, at its next set to do.
test("Enter on a set's last field ticks it and moves to the next row", async ({ page, account: _, phone }) => {
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await addExercise(page, "Barbell Bench Press - Medium Grip", "Chest");
  const squat = page.getByRole("table", { name: "Barbell Squat" });
  const bench = page.getByRole("table", { name: "Barbell Bench Press - Medium Grip" });
  await page.getByRole("button", { name: "Add set" }).first().click();

  await squat.getByLabel("Weight, set 1").fill("100");
  await page.keyboard.press("Tab");
  await expect(squat.getByLabel("Reps, set 1")).toBeFocused();
  await page.keyboard.type("5");
  await page.keyboard.press("Enter");
  await expect(squat.getByRole("button", { name: "Set 1 done" })).toHaveAttribute("aria-pressed", "true");
  await expect(squat.getByLabel("Weight, set 2")).toBeFocused();

  await page.keyboard.type("105");
  await page.keyboard.press("Tab");
  await page.keyboard.type("3");
  await page.keyboard.press("Enter");
  await expect(squat.getByRole("button", { name: "Set 2 done" })).toHaveAttribute("aria-pressed", "true");
  await expect(bench.getByLabel("Weight, set 1")).toBeFocused();
  // A set missing a value stays as it is, the focus too.
  await page.keyboard.type("60");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");
  await expect(bench.getByRole("button", { name: "Set 1 done" })).toHaveAttribute("aria-pressed", "false");
  await expect(bench.getByLabel("Reps, set 1")).toBeFocused();
  // A typo isn't ticked with the value before it: the focus goes to the field to fix, the typo stays.
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("End");
  await page.keyboard.type("x");
  await page.keyboard.press("Tab");
  await page.keyboard.type("5");
  await page.keyboard.press("Enter");
  await expect(bench.getByRole("button", { name: "Set 1 done" })).toHaveAttribute("aria-pressed", "false");
  await expect(bench.getByLabel("Weight, set 1")).toBeFocused();
  await expect(bench.getByLabel("Weight, set 1")).toHaveValue("60x");
  await page.keyboard.press("Backspace");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");
  await expect(bench.getByRole("button", { name: "Set 1 done" })).toHaveAttribute("aria-pressed", "true");

  const rail = page.getByRole("complementary", { name: "This workout" });
  if (phone) {
    await expect(rail).toHaveCount(0);
    return;
  }
  await expect(rail.getByRole("button", { name: "Finish" })).toBeVisible();
  await expect(rail.getByRole("term")).toHaveText(["Duration", "Volume", "Sets"]);
  await page.getByRole("button", { name: "Add set" }).nth(1).click();
  await rail.getByRole("button", { name: "Barbell Bench Press - Medium Grip 1/2" }).click();
  await expect(bench.getByLabel("Weight, set 2")).toBeFocused();
  await expect(rail.getByRole("button", { name: "Barbell Squat 2/2" })).toBeVisible();
});

// Enter held down repeats: only the first press ticks, so a held key doesn't tick the rows after it.
test("a held Enter ticks one set", async ({ page, account: _ }) => {
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Pullups", "Lats");
  const sets = page.getByRole("table", { name: "Pullups" });
  await page.getByRole("button", { name: "Add set" }).click();
  await sets.getByLabel("Reps, set 1").fill("8");
  await sets.getByLabel("Reps, set 2").fill("8");
  await sets.getByLabel("Reps, set 1").focus();
  await page.keyboard.down("Enter");
  await expect(sets.getByRole("button", { name: "Set 1 done" })).toHaveAttribute("aria-pressed", "true");
  await expect(sets.getByLabel("Reps, set 2")).toBeFocused();
  await page.keyboard.down("Enter"); // the key's repeat
  await page.keyboard.up("Enter");
  await expect(sets.getByRole("button", { name: "Set 2 done" })).toHaveAttribute("aria-pressed", "false");
  await page.keyboard.press("Enter");
  await expect(sets.getByRole("button", { name: "Set 2 done" })).toHaveAttribute("aria-pressed", "true");
});
