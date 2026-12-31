import type { Page } from "@playwright/test";

import { addExercise, expect, mainNav, test } from "./fixtures";

// Nothing pushes a page wider than the screen: no sideways scrolling.
test("pages fit the screen", async ({ page, account: _ }) => {
  for (const path of ["/workout", "/routines", "/routines/new", "/exercises", "/history", "/progress", "/measurements", "/feed", "/friends", "/settings", "/settings/training", "/settings/notifications", "/import"]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    const [scroll, inner] = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
    expect(scroll, `${path} is ${scroll}px wide on a ${inner}px screen`).toBeLessThanOrEqual(inner);
  }
});

/** A workout with one set ticked: the rest runs. */
async function resting(page: Page) {
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByLabel("Weight, set 1").fill("100");
  await page.getByLabel("Reps, set 1").fill("5");
  await page.getByRole("button", { name: "Set 1 done" }).click();
}

// The bottom holds the tabs and, during a workout, the rest timer: a toast must not cover them. From md there is no
// tab bar, and the toasts are at the top.
test("toasts leave the tab bar uncovered", async ({ page, account: _, phone }) => {
  await resting(page);
  await page.getByRole("button", { name: "Finish" }).click();
  await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();

  const toast = page.getByRole("region", { name: /^Notifications/ }).getByRole("listitem").filter({ hasText: "Workout saved" });
  await expect(toast).toBeVisible();
  const t = (await toast.boundingBox())!;
  if (!phone) {
    // No tab bar: the nav is the sidebar.
    expect(t.y + t.height, `toast ${JSON.stringify(t)} in the top half`).toBeLessThan(page.viewportSize()!.height / 2);
    return;
  }
  const nav = (await mainNav(page).boundingBox())!;
  expect(t.y + t.height <= nav.y || t.y >= nav.y + nav.height, `toast ${JSON.stringify(t)} over the tabs ${JSON.stringify(nav)}`).toBe(true);
});

// It slides in over the page's header: a tap on a button there must reach the button.
test("taps go through a toast on phones", async ({ page, account: _, phone }) => {
  test.skip(!phone, "from md a toast can be hovered to keep it, or swiped away");
  await resting(page);
  await page.getByRole("button", { name: "Finish" }).click();
  await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();
  const toast = page.getByRole("region", { name: /^Notifications/ }).getByRole("listitem").filter({ hasText: "Workout saved" });
  await expect(toast).toBeVisible();
  // Its lower edge: on the screen from the start of the slide.
  const hit = await toast.evaluate((el) => {
    const { x, width, bottom } = el.getBoundingClientRect();
    const under = document.elementFromPoint(x + width / 2, bottom - 4);
    return { onScreen: !!under, toast: el.contains(under) };
  });
  expect(hit).toEqual({ onScreen: true, toast: false });
});

// Away from the live workout, its way back and the rest timer: one bar right over the tabs on phones, the sidebar's
// footer from lg, never over the page.
test("the running workout sits over the tabs on phones, in the sidebar from lg", async ({ page, account: _, phone }) => {
  await resting(page);
  await page.getByRole("button", { name: "Back to the tabs" }).click();
  const timer = page.getByRole("timer", { name: "Rest" });
  const resume = page.getByRole("link", { name: /^Workout .* Resume$/ });
  await expect(timer).toBeVisible();
  await expect(resume).toBeVisible();
  const bar = (await timer.boundingBox())!;
  if (phone) {
    // One bar: the way back is in the rest timer's.
    await expect(timer.getByRole("link", { name: /Resume$/ })).toBeVisible();
    const nav = (await mainNav(page).boundingBox())!;
    expect(Math.abs(bar.y + bar.height - nav.y), `bar ${JSON.stringify(bar)} right over the tabs ${JSON.stringify(nav)}`).toBeLessThanOrEqual(1);
  } else {
    const main = (await page.getByRole("main").boundingBox())!;
    expect(bar.x + bar.width, `timer ${JSON.stringify(bar)} left of the page ${JSON.stringify(main)}`).toBeLessThanOrEqual(main.x);
  }
  await page.getByRole("button", { name: "Skip" }).click();
  await expect(timer).toBeHidden();
  await resume.click();
  await expect(page).toHaveURL(/\/live$/);
  await expect(resume).toHaveCount(0);
});

// What is opened every day is in view, what sets the app up folded or, on phones, under More; so are the version and who
// is signed in, whose menu signs out.
test("the nav has the everyday pages in view, then the rest, the version and signing out", async ({ page, account, phone }) => {
  await page.goto("/workout");
  const links = mainNav(page).getByRole("link");
  const setup = ["Routines", "Programs", "Exercises", "Training", "Notifications", "Your data"];
  if (phone) {
    await expect(links).toHaveText(["Workout", "History", "Stats", "Feed"]);
    await mainNav(page).getByRole("button", { name: "More" }).click();
    await expect(page.getByRole("dialog").getByRole("link")).toHaveText(["Body", "Friends", ...setup]);
  } else {
    const everyday = ["Workout", "History", "Stats", "Body", "Feed", "Friends"];
    await expect(links).toHaveText(everyday);
    for (const group of ["Plan", "Settings"]) await mainNav(page).getByRole("button", { name: group }).click();
    await expect(links).toHaveText([...everyday, ...setup]);
  }
  await expect(page.getByText(/^v\d+\.\d+\.\d+$/)).toBeVisible();
  const user = page.getByRole("button", { name: /, account menu$/ });
  await expect(user).toContainText(account.email);
  await user.click();
  await page.getByRole("menuitem", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
});
