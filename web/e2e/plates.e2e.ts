import { addExercise, expect, navTo, tab, test } from "./fixtures";

test("the bar is drawn loaded for the next set, with the plates you own", async ({ page, account: _ }) => {
  await tab(page, "Workout").click();
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  const line = page.getByRole("button", { name: "Plates for Barbell Squat" });
  await expect(line).toHaveText("Plates");
  await page.getByLabel("Weight, set 1").fill("100");
  await expect(line).toHaveText("25 + 15 a side");

  // The sheet starts from the set's weight, without the keyboard over the bar.
  await line.click();
  const sheet = page.getByRole("dialog", { name: "Plates" });
  const weight = sheet.getByLabel("Weight (kg)");
  const bar = sheet.getByRole("list", { name: "Plates on each side" }).getByRole("listitem");
  await expect(weight).toHaveValue("100");
  await expect(weight).not.toBeFocused();
  await expect(bar).toHaveText(["25", "15"]);
  await sheet.getByRole("button", { name: "2.5 kg heavier" }).click();
  await expect(weight).toHaveValue("102.5");
  await expect(bar).toHaveText(["25", "15", "1.25"]);
  await sheet.getByRole("button", { name: "2.5 kg lighter" }).click();

  // A warm-up set shows on the bar, and goes back to the work on a second tap.
  const warmups = sheet.getByRole("list", { name: "Warm-up sets" });
  await expect(warmups.getByRole("listitem")).toHaveText(["20 × 10", "45 × 5", "70 × 3", "90 × 2"]);
  await warmups.getByRole("button", { name: "70 × 3" }).click();
  await expect(bar).toHaveText(["25"]);
  await warmups.getByRole("button", { name: "70 × 3" }).click();
  await expect(bar).toHaveText(["25", "15"]);
  await weight.fill("101");
  await expect(sheet.getByText("1 kg can't be loaded with your plates.")).toBeVisible();
  await weight.fill("100");

  // No 25s at this gym, and a 15 kg bar.
  await sheet.getByRole("button", { name: "Your bar and plates" }).click();
  const sizes = sheet.getByRole("group", { name: "Plate sizes you have" });
  await sizes.getByRole("button", { name: "25", exact: true }).click();
  await expect(sizes.getByRole("button", { name: "25", exact: true })).toHaveAttribute("aria-pressed", "false");
  await sheet.getByLabel("Bar (kg)").fill("15");
  await sheet.getByLabel("Bar (kg)").press("Enter");
  await expect(bar).toHaveText(["20", "20", "2.5"]);
  await page.keyboard.press("Escape");
  await expect(line).toHaveText("20 + 20 + 2.5 a side");

  // The settings have them too.
  await navTo(page, "Training");
  const mine = page.getByRole("group", { name: "Plate sizes you have" });
  await expect(mine.getByRole("button", { name: "25", exact: true })).toHaveAttribute("aria-pressed", "false");
  await expect(mine.getByRole("button", { name: "20", exact: true })).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByLabel("Bar (kg)")).toHaveValue("15");
});
