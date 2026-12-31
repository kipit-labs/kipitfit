import type { Locator, Page } from "@playwright/test";

import { ulid } from "../src/features/live/ulid";
import { addExercise, ADMIN, expect, inviteLink, navTo, PASSWORD, test } from "./fixtures";

// Every page and every tab, opened once: a render error shows the router's error page instead of throwing, so the
// page fixture's uncaught-error check alone wouldn't see it. The journeys test what pages do; this, that they open.

/** Waits for where to show and the page's loading to settle, then checks the page didn't crash rendering it. */
async function renders(page: Page, where: Locator) {
  await expect(where).toBeVisible();
  await expect(page.getByRole("status", { name: "Loading" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Unexpected Application Error!" })).toHaveCount(0);
}

/** Opens every tab of the page's tab list, in order. */
async function everyTab(page: Page) {
  const tabs = page.getByRole("main").getByRole("tablist").getByRole("tab");
  await expect(tabs.first()).toBeVisible();
  for (const name of await tabs.allInnerTexts()) {
    await tabs.filter({ hasText: name }).click();
    await renders(page, page.getByRole("tabpanel", { name, exact: true }));
  }
}

const title = (page: Page) => page.getByRole("main").getByRole("heading", { level: 1 });

// Both projects run it: phone size, and desktop with the sidebar.
test("every page and tab opens, with a routine trained and a friend's workout", async ({ page, account: _, friend: bo, phone }) => {
  // The data the pages show: a routine, trained live with a set logged, saved.
  await page.goto("/routines/new");
  await renders(page, title(page));
  await page.getByLabel("Routine name").fill("Leg day");
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByLabel("Weight, set 1").fill("100");
  await page.getByLabel("Reps, set 1").fill("5");
  await page.getByRole("button", { name: "Save" }).click();
  await page.getByRole("button", { name: "Start routine" }).click();
  await renders(page, page.getByRole("heading", { name: "Leg day", level: 1 }));
  await page.getByRole("button", { name: "Set 1 done" }).click();
  await renders(page, page.getByRole("timer", { name: "Rest" }));
  await page.getByRole("button", { name: "Finish" }).click();
  await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();
  await expect(page.getByText("Workout saved")).toBeVisible();

  // A weigh-in for the body page's chart; Bo, a friend, trained: the feed and his profile.
  expect((await page.request.post("/api/measurements", { data: { kind: "weight", value: 80_000, measuredAt: new Date().toISOString() } })).ok()).toBe(true);
  const ana = await (await page.request.get("/api/me")).json();
  const boId = (await (await bo.request.get("/api/me")).json()).id;
  expect((await page.request.put(`/api/social/friends/${boId}`)).ok()).toBe(true);
  expect((await bo.request.put(`/api/social/friends/${ana.id}`)).ok()).toBe(true);
  const squat = (await (await bo.request.get("/api/exercises")).json()).find((e: { name: string }) => e.name === "Barbell Squat").id;
  const start = Date.now() - 3600_000;
  const trained = await bo.request.put(`/api/workouts/${ulid(start)}`, {
    data: {
      title: "Bo's squats",
      visibility: "friends",
      startedAt: new Date(start).toISOString(),
      endedAt: new Date(start + 1800_000).toISOString(),
      exercises: [{ exerciseId: squat, sets: [{ type: "normal", weightG: 80_000, reps: 5 }] }],
    },
  });
  expect(trained.ok()).toBe(true);

  for (const path of ["/feed", "/workout", "/routines", "/programs", "/programs/new", "/exercises", "/history", "/progress", "/measurements", "/settings", "/settings/training", "/settings/notifications", "/import", "/friends", `/users/${boId}`]) {
    await page.goto(path);
    await renders(page, title(page));
  }
  await page.goto("/feed");
  await expect(page.getByRole("link", { name: /^Bo .*Bo's squats/ })).toBeVisible();
  // From lg, beside the feed: your week and your friends.
  if (!phone) await expect(page.getByRole("complementary", { name: "Your week and friends" }).getByRole("link", { name: "All friends" })).toBeVisible();
  // Old addresses still lead somewhere.
  for (const old of ["/me", "/settings/security"]) {
    await page.goto(old);
    await expect(page).toHaveURL(/\/settings$/);
  }
  await renders(page, page.getByRole("heading", { name: "Account", level: 1 }));

  await page.goto("/workout");
  await page.getByRole("link", { name: /^Leg day/ }).click();
  await renders(page, page.getByLabel("Routine name"));
  await expect(page.getByLabel("Routine name")).toHaveValue("Leg day");

  // From the history to the workout, from it to its exercise.
  await page.goto("/history");
  await page.getByRole("link", { name: /^Leg day/ }).click();
  await renders(page, page.getByRole("heading", { name: "Leg day", level: 1 }));
  await page.getByRole("link", { name: /^Barbell Squat/ }).click();
  await renders(page, page.getByRole("heading", { name: "Barbell Squat", level: 1 }));
  // Tabs on phones; from lg the records beside the details, the history in a table below.
  if (phone) await everyTab(page);
  else {
    await expect(page.getByRole("region", { name: "Records" })).toContainText("100 kg");
    await expect(page.getByRole("table", { name: "History" }).getByRole("row")).toHaveCount(2);
  }
});

test("the signed-out pages and the admin's pages open", async ({ page, admin, baseURL }) => {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto(await inviteLink(baseURL, email));
  await renders(page, page.getByRole("heading", { name: "You're invited" }));
  await page.goto("/register");
  await renders(page, page.getByRole("heading", { name: "Create your account" }));
  await page.goto("/verify-email#token=nope");
  await renders(page, page.getByRole("heading", { name: "Confirm your email" }));
  await page.goto("/forgot-password");
  await renders(page, page.getByRole("heading", { name: "Forgot your password?" }));
  await page.goto("/reset-password#token=nope");
  await renders(page, page.getByRole("heading", { name: "Choose a new password" }));
  // Nothing to link in this browser.
  await page.goto("/link-account");
  await renders(page, page.getByRole("heading", { name: "Sign in again" }));
  await page.goto("/");
  await renders(page, title(page));
  await page.goto("/login");
  await renders(page, page.getByRole("heading", { name: "Sign in" }));
  // The admin's password asks for the second step. (Its code is the admin fixture's: two sign-ins in one 30 s
  // window would reuse a code, which the server refuses.)
  await page.getByLabel("Email").fill(ADMIN);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await renders(page, page.getByRole("heading", { name: "Two-step sign-in" }));
  // "/" too shows it, not the home page: a sign-in at the provider may land there.
  await page.goto("/");
  await renders(page, page.getByRole("heading", { name: "Two-step sign-in" }));

  await admin.goto("/");
  await navTo(admin, "People");
  await renders(admin, admin.getByRole("heading", { name: "People", level: 1 }));
  // The invites the admin made.
  await renders(admin, admin.getByRole("list", { name: "Pending invites" }).getByText(email));
  await navTo(admin, "Audit log");
  await renders(admin, admin.getByRole("heading", { name: "Audit log", level: 1 }));
  await admin.goto("/admin/invites");
  await renders(admin, admin.getByRole("heading", { name: "People", level: 1 }));
});
