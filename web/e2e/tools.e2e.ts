import { addExercise, expect, tab, test } from "./fixtures";

test("the plate calculator loads the plates you own, from the tools and the live workout", async ({ page, account: _ }) => {
  await tab(page, "Workout").click();
  await page.getByRole("link", { name: /^Tools/ }).click();
  await expect(page.getByRole("heading", { name: "Tools", level: 1 })).toBeVisible();

  // 100 kg on the standard set: 25 + 15 a side, and the warm-up from the bar.
  await page.getByLabel("Target (kg)").fill("100");
  await expect(page.getByRole("list", { name: "Plates on each side" }).getByRole("listitem")).toHaveText(["25", "15"]);
  await expect(page.getByRole("list", { name: "Warm-up sets" }).getByRole("listitem")).toHaveText(["20 kg × 10", "45 kg × 5", "70 kg × 3", "90 kg × 2"]);

  // One-rep max from 100 kg × 5.
  await page.getByLabel("Weight (kg)").fill("100");
  await page.getByLabel("Reps").fill("5");
  await expect(page.getByText("Estimated 1RM: 116.67 kg")).toBeVisible();
  await expect(page.getByRole("list", { name: "Weight for each rep count" }).getByRole("listitem").nth(4)).toContainText("100 kg");

  // No 25s at this gym, and a 15 kg bar.
  const sizes = page.getByRole("group", { name: "Plate sizes you have" });
  await sizes.getByRole("button", { name: "25", exact: true }).click();
  await expect(sizes.getByRole("button", { name: "25", exact: true })).toHaveAttribute("aria-pressed", "false");
  await page.getByLabel("Bar (kg)").fill("15");
  await page.getByLabel("Bar (kg)").press("Enter");
  await expect(page.getByText("Bar: 15 kg, then on each side:")).toBeVisible();
  await expect(page.getByRole("list", { name: "Plates on each side" }).getByRole("listitem")).toHaveText(["20", "20", "2.5"]);

  // In a live workout, from the barbell exercise's menu, for the set's weight.
  await tab(page, "Workout").click();
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByLabel("Weight, set 1").fill("60");
  await page.getByRole("button", { name: "Options for Barbell Squat" }).click();
  await page.getByRole("menuitem", { name: "Plate calculator" }).click();
  const sheet = page.getByRole("dialog", { name: "Plate calculator" });
  await expect(sheet.getByLabel("Target (kg)")).toHaveValue("60");
  await expect(sheet.getByRole("list", { name: "Plates on each side" }).getByRole("listitem")).toHaveText(["20", "2.5"]);
});
