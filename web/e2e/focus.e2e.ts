import type { Page } from "@playwright/test";

import { addExercise, expect, navTo, openSecurity, tab, test } from "./fixtures";

const heading = (page: Page, name: string) => page.getByRole("main").getByRole("heading", { level: 1, name, exact: true });

/** The page shown is name's: its heading has the focus and the tab says it. */
async function opened(page: Page, name: string, title = name) {
  await expect(heading(page, name)).toBeFocused();
  await expect(page).toHaveTitle(`${title} · kipitfit`);
}

// A link swaps the page without a load: screen readers and the keyboard start at its heading, the tab says which it is.
test("a link moves the focus to the page's heading and names the tab", async ({ page, account: _, phone }) => {
  await tab(page, "Settings").click();
  await opened(page, "Settings");
  await navTo(page, "Friends"); // on phones from the feed
  await opened(page, "Friends");
  await page.goBack();
  await opened(page, phone ? "Feed" : "Settings");
  await openSecurity(page);
  await opened(page, "Security");

  // An exercise names its own tab.
  await navTo(page, "Exercises");
  await opened(page, "Exercises");
  await page.getByRole("searchbox", { name: "Search exercises" }).fill("Barbell Squat");
  await page.getByRole("link", { name: /^Barbell Squat Quadriceps/ }).click();
  await opened(page, "Barbell Squat");

  await tab(page, "Settings").click();
  await page.getByRole("radio", { name: "Français" }).click();
  await expect(page).toHaveTitle("Réglages · kipitfit");
  await navTo(page, "Amis", "Principal");
  await opened(page, "Amis");
});

test("signing out leaves the app's name alone in the tab", async ({ page, account: _ }) => {
  await tab(page, "Settings").click();
  await opened(page, "Settings");
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
  await expect(page).toHaveTitle("kipitfit");
});

test("a workout and a person name their tabs; training, the field typed in keeps the focus", async ({ page, account: _, friend: bo }) => {
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await opened(page, "Workout");
  await addExercise(page, "Barbell Squat", "Quadriceps");
  const weight = page.getByLabel("Weight, set 1");
  await weight.click();
  // The clock ticks, the set changes, the page's heading stays there: none takes the focus.
  const clock = page.getByRole("definition").first();
  const before = await clock.innerText();
  await page.keyboard.type("100");
  await expect(clock).not.toHaveText(before);
  await expect(weight).toBeFocused();
  await page.keyboard.type(".5");
  await expect(weight).toHaveValue("100.5");
  await page.getByLabel("Reps, set 1").fill("5");
  await page.getByRole("button", { name: "Set 1 done" }).click();
  await page.getByRole("button", { name: "Finish" }).click();
  const finish = page.getByRole("dialog", { name: "Finish workout" });
  await finish.getByLabel("Title").fill("Leg day");
  await finish.getByRole("button", { name: "Save workout" }).click();
  await opened(page, "Workout");

  await navTo(page, "History");
  await page.getByRole("link", { name: /^Leg day/ }).click();
  await opened(page, "Leg day");

  const { id } = await (await bo.request.get("/api/me")).json();
  await page.goto(`/users/${id}`);
  await expect(page).toHaveTitle("Bo · kipitfit");
});
