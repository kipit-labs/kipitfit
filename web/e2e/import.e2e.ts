import { readFileSync } from "node:fs";

import { expect, tab, test } from "./fixtures";

// A synthetic Hevy export: two workouts, one exercise the library has under another name, one it doesn't have.
const hevy = [
  `"title","start_time","end_time","description","exercise_title","superset_id","exercise_notes","set_index","set_type","weight_kg","reps","distance_km","duration_seconds","rpe"`,
  `"Push","21 Nov 2026, 18:00","21 Nov 2026, 19:05","","Bench Press (Barbell)","","","0","warmup","40","10","","",""`,
  `"Push","21 Nov 2026, 18:00","21 Nov 2026, 19:05","","Bench Press (Barbell)","","","1","normal","100","5","","","8"`,
  `"Push","21 Nov 2026, 18:00","21 Nov 2026, 19:05","","Zercher Carry","","","0","normal","","","0.04","30",""`,
  `"Legs","19 Nov 2026, 18:00","19 Nov 2026, 19:00","","Squat (Barbell)","","","0","normal","120","5","","",""`,
].join("\n");

const file = { name: "hevy.csv", mimeType: "text/csv", buffer: Buffer.from(hevy) };

test("a Hevy history is imported, its exercises matched, not twice, and exported", async ({ page, account: _ }) => {
  await tab(page, "Settings").click();
  await page.getByRole("link", { name: /^Your data/ }).click();
  await expect(page.getByRole("heading", { name: "Your data", level: 1 })).toBeVisible();

  await page.getByLabel("Export file").setInputFiles({ name: "notes.csv", mimeType: "text/csv", buffer: Buffer.from("a,b\n1,2\n") });
  await expect(page.getByRole("alert")).toHaveText("This isn't a Hevy or Strong CSV export.");

  await page.getByLabel("Export file").setInputFiles(file);
  await expect(page.getByText("2 workouts from Hevy")).toBeVisible();
  const bench = page.getByRole("listitem", { name: "Bench Press (Barbell)" });
  await expect(bench).toContainText("As Barbell Bench Press - Medium Grip · 2 sets");
  await expect(page.getByRole("listitem", { name: "Zercher Carry" })).toContainText("New exercise · Distance and duration · 1 set");

  // The squat goes in as a front squat instead.
  const squat = page.getByRole("listitem", { name: "Squat (Barbell)" });
  await expect(squat).toContainText("As Barbell Squat");
  await squat.getByRole("button", { name: "Change what Squat (Barbell) is imported as" }).click();
  await page.getByRole("menuitem", { name: "Pick an exercise" }).click();
  const picker = page.getByRole("dialog", { name: "Replace exercise" });
  await picker.getByRole("searchbox", { name: "Search exercises" }).fill("Front Barbell Squat");
  await picker.getByRole("button", { name: /^Front Barbell Squat Quadriceps ·/ }).click();
  await expect(picker).toBeHidden();
  await expect(squat).toContainText("As Front Barbell Squat");

  // The bench becomes an exercise of its own.
  await bench.getByRole("button", { name: "Change what Bench Press (Barbell) is imported as" }).click();
  await page.getByRole("menuitem", { name: "Import as a new exercise" }).click();
  await expect(bench).toContainText("New exercise · Weight and reps · 2 sets");

  await page.getByRole("button", { name: "Import 2 workouts" }).click();
  await expect(page.getByText("2 workouts imported")).toBeVisible();
  await expect(page).toHaveURL(/\/history$/);
  await expect(page.getByRole("link", { name: /^Push/ })).toBeVisible();
  await page.getByRole("link", { name: /^Legs/ }).click();
  await expect(page.getByText("Front Barbell Squat")).toBeVisible();

  // The same file again: nothing new, the pick remembered.
  await page.goto("/import");
  await page.getByLabel("Export file").setInputFiles(file);
  await expect(page.getByText("2 are already in your history: they are skipped.")).toBeVisible();
  await expect(squat).toContainText("As Front Barbell Squat");
  await expect(page.getByRole("listitem", { name: "Zercher Carry" })).toContainText("As Zercher Carry");
  await expect(bench).toContainText("As Bench Press (Barbell)");
  await expect(page.getByRole("button", { name: "Nothing new to import" })).toBeDisabled();

  // The workouts go out as a Hevy CSV, with the exercises they were imported as.
  const [download] = await Promise.all([page.waitForEvent("download"), page.getByRole("link", { name: "Workouts (CSV)" }).click()]);
  expect(download.suggestedFilename()).toMatch(/^kipitfit-\d{4}-\d{2}-\d{2}\.csv$/);
  const csv = readFileSync(await download.path(), "utf8");
  expect(csv).toContain('Legs,"19 Nov 2026, 18:00","19 Nov 2026, 19:00",,Front Barbell Squat,,,0,normal,120,5,,,');
});
