import { addExercise, expect, navTo, tab, test } from "./fixtures";

test("bodyweight and measurements are logged and followed over time", async ({ page, account: _, phone }) => {
  await navTo(page, "Body");
  await expect(page.getByRole("heading", { name: "Body", level: 1 })).toBeVisible();
  await expect(page.getByText("Nothing logged yet")).toBeVisible();

  // Two weigh-ins, the later one typed with a decimal comma.
  await page.getByLabel("Value (kg)").fill("82.4");
  await page.getByLabel("Date").fill("2026-11-01");
  await page.getByRole("button", { name: "Save" }).click();
  // A list on phones, a table from lg: an entry a value.
  const history = page.getByRole(phone ? "list" : "table", { name: "History" });
  const entries = phone ? history.getByRole("listitem") : history.getByRole("row").filter({ has: page.getByRole("cell") });
  await expect(entries).toHaveCount(1);
  await expect(page.getByLabel("Value (kg)")).toHaveValue("");
  await page.getByLabel("Value (kg)").fill("81,6");
  await page.getByLabel("Date").fill("2026-11-15");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(entries).toHaveCount(2);
  await expect(entries.first()).toContainText("81.6 kg");
  await expect(page.getByRole("img", { name: "Bodyweight over time" })).toBeVisible();

  // The waist is its own list, in cm; a word isn't a value.
  await page.getByRole("combobox", { name: "Measurement" }).click();
  await page.getByRole("option", { name: "Waist" }).click();
  await expect(page.getByText("Nothing logged yet")).toBeVisible();
  await page.getByLabel("Value (cm)").fill("abc");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("alert")).toHaveText("Enter a number above 0.");
  await page.getByLabel("Value (cm)").fill("82");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(entries).toHaveCount(1);
  await expect(history).toContainText("82 cm");

  // Back on the bodyweight, the latest weigh-in goes.
  await page.getByRole("combobox", { name: "Measurement" }).click();
  await page.getByRole("option", { name: "Bodyweight" }).click();
  await entries.first().getByRole("button", { name: "Delete value" }).click();
  await expect(entries).toHaveCount(1);
  await expect(history).toContainText("82.4 kg");
  await expect(page.getByRole("img", { name: "Bodyweight over time" })).toHaveCount(0);

  // A weighted dip moves the bodyweight too: (82.4 + 10) kg × 8.
  await tab(page, "Workout").click();
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Weighted Bench Dip", "Triceps");
  await page.getByLabel("Weight, set 1").fill("10");
  await page.getByLabel("Reps, set 1").fill("8");
  await page.getByRole("button", { name: "Set 1 done" }).click();
  await expect(page.getByRole("definition").filter({ hasText: "739.2 kg" })).toBeVisible();
});
