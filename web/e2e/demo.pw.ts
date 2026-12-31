import { expect, test } from "@playwright/test";

let errors: string[];
test.beforeEach(({ page }) => {
  errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
});
test.afterEach(() => expect(errors, "uncaught errors in the page").toEqual([]));

test("opens signed in with training in it, in the language asked for", async ({ page }) => {
  await page.goto("?lang=fr");
  await expect(page.getByRole("button", { name: "Démarrer Séance push" })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText("Démo avec un entraînement inventé.")).toBeVisible();
  await expect(page.getByText("Développé couché à la barre").first()).toBeVisible();
});

test("shows how far it is while it downloads, and says when it can't start", async ({ page, browserName }) => {
  test.skip(browserName === "webkit", "Playwright can't hold a worker's request in WebKit");
  await page.route("**/server-*.bin", (route) => route.abort());
  await page.goto("?lang=en");
  await expect(page.getByText("The demo couldn't start")).toBeVisible();
  await expect(page.getByRole("progressbar")).toBeHidden();
  await page.unroute("**/server-*.bin");
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/server-*.bin", async (route) => {
    await held;
    await route.continue();
  });
  await page.goto("?lang=en");
  await expect(page.getByText("Getting the demo ready…")).toBeVisible();
  await expect(page.getByRole("progressbar")).toBeVisible();
  release();
  await expect(page.getByRole("heading", { name: "Routines" })).toBeVisible({ timeout: 30_000 });
});

test("a workout is started, logged and saved", async ({ page }) => {
  await page.goto("?lang=en");
  await page.getByRole("button", { name: "Start Push day" }).click({ timeout: 30_000 });
  const bench = page.getByRole("table", { name: /^Barbell Bench Press/ });
  // Last time's numbers fill a set ticked without typing.
  await bench.getByRole("button", { name: "Set 1 done" }).click();
  await expect(bench.getByLabel("Weight, set 1")).toHaveValue("102.5");
  await page.getByRole("button", { name: "Finish" }).click();
  await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();
  await expect(page.getByText("Workout saved")).toBeVisible();
  await expect(page.getByRole("region", { name: "Done for today" })).toBeVisible();
});

test("friends' workouts are in the feed", async ({ page }) => {
  await page.goto("?lang=en");
  await page.getByRole("link", { name: "Feed" }).click({ timeout: 30_000 });
  await expect(page.getByRole("main").getByText("Leg day").first()).toBeVisible();
});

test("an address of the app opens after a first visit, and the export downloads", async ({ page }) => {
  test.slow(); // the demo starts three times
  await page.goto("?lang=en");
  await expect(page.getByRole("heading", { name: "Routines" })).toBeVisible({ timeout: 30_000 });
  await page.goto("import");
  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: "CSV" }).first().click({ timeout: 30_000 });
  expect(await (await download).failure()).toBeNull();
  await page.goto("settings/security");
  await expect(page.getByText("Not in the demo: a passkey would stay")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("button", { name: "Add a passkey" })).toBeDisabled();
});
