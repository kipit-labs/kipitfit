import { ulid } from "../src/features/live/ulid";
import { expect, mainNav, test } from "./fixtures";

// From lg the history is a table to sort by any column; on phones it stays a list of cards.
test("the history sorts by its columns from lg, a list on phones", async ({ page, account: _, phone }) => {
  const exercises = await (await page.request.get("/api/exercises")).json();
  const squat = exercises.find((e: { name: string }) => e.name === "Barbell Squat").id;
  const day = 86_400_000;
  // Each column sorts them in another order than the one before it.
  for (const [title, daysAgo, minutes, sets, kg] of [
    ["Short", 3, 20, 3, 20],
    ["Long", 2, 90, 1, 100],
    ["Middle", 1, 45, 2, 40],
  ] as const) {
    const start = Date.now() - daysAgo * day;
    const res = await page.request.put(`/api/workouts/${ulid(start)}`, {
      data: {
        title,
        visibility: "private",
        startedAt: new Date(start).toISOString(),
        endedAt: new Date(start + minutes * 60_000).toISOString(),
        exercises: [{ exerciseId: squat, sets: Array.from({ length: sets }, () => ({ type: "normal", weightG: kg * 1000, reps: 5 })) }],
      },
    });
    expect(res.ok(), title).toBe(true);
  }
  await page.goto("/history");
  if (phone) {
    await expect(page.getByRole("link", { name: /^Middle/ })).toBeVisible();
    await expect(page.getByRole("table")).toHaveCount(0);
    return;
  }

  const table = page.getByRole("table", { name: "History" });
  const titles = table.getByRole("link");
  const duration = table.getByRole("columnheader", { name: "Duration" });
  await expect(titles).toHaveText(["Middle", "Long", "Short"]);
  await expect(table.getByRole("columnheader", { name: "Date" })).toHaveAttribute("aria-sort", "descending");

  await duration.getByRole("button").click();
  await expect(titles).toHaveText(["Long", "Middle", "Short"]);
  await expect(duration).toHaveAttribute("aria-sort", "descending");
  await expect(table.getByRole("columnheader", { name: "Date" })).not.toHaveAttribute("aria-sort");
  await duration.getByRole("button").click();
  await expect(titles).toHaveText(["Short", "Middle", "Long"]);
  await expect(duration).toHaveAttribute("aria-sort", "ascending");

  // Text sorts from A first.
  await table.getByRole("columnheader", { name: "Workout" }).getByRole("button").click();
  await expect(titles).toHaveText(["Long", "Middle", "Short"]);
  const sets = table.getByRole("columnheader", { name: "Sets" });
  await sets.getByRole("button").click();
  await expect(titles).toHaveText(["Short", "Middle", "Long"]);
  await expect(sets).toHaveAttribute("aria-sort", "descending");
  const volume = table.getByRole("columnheader", { name: "Volume" });
  await volume.getByRole("button").click();
  await expect(titles).toHaveText(["Long", "Middle", "Short"]);
  await expect(volume).toHaveAttribute("aria-sort", "descending");
  await expect(sets).not.toHaveAttribute("aria-sort");
  // All the history is loaded: nothing to say about it.
  await expect(table.getByText(/^Sorted among/)).toHaveCount(0);
  await expect(table.getByRole("row").filter({ hasText: "Long" })).toContainText("1:30:00");

  await titles.filter({ hasText: "Short" }).click();
  await expect(page.getByRole("heading", { name: "Short", level: 1 })).toBeVisible();
});

// Beyond a page of history, only the loaded workouts sort: the table says so, but not for the date, its own order.
test("a long history says what it sorts", async ({ page, account: _, phone }) => {
  test.skip(phone, "a list on phones");
  const exercises = await (await page.request.get("/api/exercises")).json();
  const squat = exercises.find((e: { name: string }) => e.name === "Barbell Squat").id;
  for (let n = 1; n <= 21; n++) {
    const start = Date.now() - n * 86_400_000;
    const res = await page.request.put(`/api/workouts/${ulid(start)}`, {
      data: {
        title: `Day ${n}`,
        visibility: "private",
        startedAt: new Date(start).toISOString(),
        endedAt: new Date(start + 1_800_000).toISOString(),
        exercises: [{ exerciseId: squat, sets: [{ type: "normal", weightG: 60_000, reps: 5 }] }],
      },
    });
    expect(res.ok()).toBe(true);
  }
  await page.goto("/history");
  const table = page.getByRole("table", { name: "History" });
  await expect(table.getByRole("link")).toHaveCount(20);
  const note = table.getByText("Sorted among the 20 most recent workouts");
  await expect(note).toHaveCount(0);
  await table.getByRole("columnheader", { name: "Duration" }).getByRole("button").click();
  await expect(note).toBeVisible();
  await page.getByRole("button", { name: "Show more" }).click();
  await expect(table.getByRole("link")).toHaveCount(21);
  await expect(note).toHaveCount(0);
});

// The workout's own actions: Edit and Save as routine at hand, Delete in a menu, after a confirmation.
test("a workout is deleted from its menu", async ({ page, account: _, phone }) => {
  const exercises = await (await page.request.get("/api/exercises")).json();
  const squat = exercises.find((e: { name: string }) => e.name === "Barbell Squat").id;
  const start = Date.now() - 3_600_000;
  const id = ulid(start);
  const res = await page.request.put(`/api/workouts/${id}`, {
    data: {
      title: "Gone soon",
      visibility: "private",
      startedAt: new Date(start).toISOString(),
      endedAt: new Date(start + 1_800_000).toISOString(),
      exercises: [{ exerciseId: squat, sets: [{ type: "normal", weightG: 60_000, reps: 5 }] }],
    },
  });
  expect(res.ok()).toBe(true);
  await page.goto(`/workouts/${id}`);
  await expect(page.getByRole("button", { name: "Edit" })).toBeVisible();
  // A workout is under History (under Workout on phones): its section is highlighted, no nav link is the page.
  await expect(mainNav(page).getByRole("link", { name: phone ? "Workout" : "History", exact: true })).toHaveAttribute("aria-current", "true");
  await expect(mainNav(page).locator('[aria-current="page"]')).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Delete" })).toHaveCount(0);
  await page.getByRole("button", { name: "Options for Gone soon" }).click();
  await page.getByRole("menuitem", { name: "Delete" }).click();
  const confirm = page.getByRole("alertdialog", { name: "Delete Gone soon?" });
  await confirm.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByText("Workout deleted")).toBeVisible();
  await expect(page).toHaveURL(/\/history$/);
  if (!phone) await expect(mainNav(page).getByRole("link", { name: "History", exact: true })).toHaveAttribute("aria-current", "page");
  await expect(page.getByText("No workouts yet")).toBeVisible();
});
