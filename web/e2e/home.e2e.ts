import type { Page } from "@playwright/test";

import { CONNECTED_APP } from "../playwright.config";
import { expect, openAccount, PASSWORD, tab, test } from "./fixtures";

const headline = (page: Page) => page.getByRole("heading", { level: 1, name: "Load it, lift it, log it." });
const account = (page: Page) => page.getByRole("navigation", { name: "Account" });

/** The app shell the service worker keeps: whether it is there, and is the app. */
const shell = (page: Page) =>
  page.evaluate(async () => {
    const kept = await caches.match("/", { cacheName: "app" });
    return kept ? ((await kept.text()).includes('id="root"') ? "app" : "something else") : "nothing";
  });

test("the home page says what kipitfit is and leads to signing up and in", async ({ page }) => {
  const outside: string[] = [];
  const refused: string[] = [];
  page.on("request", (r) => new URL(r.url()).hostname !== "localhost" && !r.url().startsWith("data:") && outside.push(r.url()));
  page.on("console", (m) => m.type() === "error" && refused.push(m.text()));
  await page.goto("/");
  await expect(headline(page)).toBeVisible();
  await expect(page.locator("script[type=module]")).toHaveCount(0); // no app, no React
  const [scroll, inner] = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
  expect(scroll).toBeLessThanOrEqual(inner);
  expect(outside, "requests to other sites").toEqual([]);
  expect(refused, "console errors, the CSP's included").toEqual([]);

  await page.getByRole("main").getByRole("link", { name: "Create an account" }).first().click();
  await expect(page.getByRole("heading", { name: "Create your account" })).toBeVisible();
  await page.goto("/");
  await account(page).getByRole("link", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
});

test("the language picked on the home page is the app's too", async ({ page }) => {
  await page.goto("/");
  await account(page).getByRole("link", { name: "Français" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Chargez, soulevez, notez." })).toBeVisible();
  await expect(page).toHaveURL(/\/$/);
  await page.getByRole("navigation", { name: "Compte" }).getByRole("link", { name: "Se connecter" }).click();
  await expect(page.getByRole("heading", { name: "Connexion", exact: true })).toBeVisible();
});

test("signed in, / is the app, also when going back to a home page left open", async ({ page, account: ana }) => {
  await page.goto("/");
  await expect(page).toHaveURL(/\/workout$/);
  await page.context().clearCookies();
  await page.goto("/");
  await account(page).getByRole("link", { name: "Sign in" }).click();
  await page.getByLabel("Email").fill(ana.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/workout$/);
  await page.goBack();
  await expect(tab(page, "Workout")).toBeVisible();
  await expect(headline(page)).toHaveCount(0);
});

// A public page's Sign in leads back to it, with no home page between.
test("signing in from a shared page comes back to it", async ({ page, guest, account: ana }) => {
  const { id } = await (await page.request.get("/api/me")).json();
  await guest.goto(`/users/${id}`);
  await guest.getByRole("link", { name: "Sign in" }).first().click();
  await expect(guest).toHaveURL(/\/login$/);
  await guest.getByLabel("Email").fill(ana.email);
  await guest.getByLabel("Password").fill(PASSWORD);
  await guest.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(guest).toHaveURL(new RegExp(`/users/${id}$`));
});

// The app opens offline from the page kept for "/": the home page must never be that one.
test("the home page never takes the offline app's place", async ({ page, context, account: _ }) => {
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.goto("/workout");
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true);
  await expect.poll(() => shell(page)).toBe("app");
  await openAccount(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
  // The answer the app shows offline.
  await expect.poll(() => page.evaluate(async () => (await (await caches.match("/api/auth/state"))?.json())?.user ?? "signed out")).toBe("signed out");

  await page.goto("/");
  await expect(headline(page)).toBeVisible();
  expect(await shell(page)).toBe("app");
  await context.setOffline(true);
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
});

// The worker from before the home page kept whatever "/" answered, in a cache named "shell": the new one doesn't use it.
test("a new service worker drops a home page kept as the app", async ({ page, context }) => {
  await page.goto("/");
  await page.evaluate(async () => {
    const html = await (await fetch("/")).text();
    await (await caches.open("shell")).put("/", new Response(html, { headers: { "Content-Type": "text/html; charset=utf-8" } }));
  });
  await page.goto("/login"); // registers the worker
  await page.evaluate(() => navigator.serviceWorker.ready);
  await expect.poll(() => shell(page)).toBe("app");
  await expect.poll(() => page.evaluate(() => caches.has("shell"))).toBe(false);
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true);
  await page.reload({ waitUntil: "networkidle" }); // the worker, now in charge, keeps the fonts too
  await context.setOffline(true);
  await page.goto("/");
  await expect(page).toHaveTitle("kipitfit");
  await expect(headline(page)).toHaveCount(0);
});

test.describe("where a provider is the only way in", () => {
  test.use({ baseURL: CONNECTED_APP, serviceWorkers: "block" });

  test("the home page only offers to sign in, which goes to the provider and back", async ({ page }) => {
    await page.goto("/");
    await expect(headline(page)).toBeVisible();
    await expect(page.getByRole("link", { name: "Create an account" })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "Sign in" })).toHaveCount(3);
    await account(page).getByRole("link", { name: "Sign in" }).click();
    await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
    await page.getByLabel("Email").fill(`e2e-${crypto.randomUUID()}@e2e.test`);
    await page.getByLabel("Name").fill("Ana");
    await page.getByRole("button", { name: "Sign in" }).click();
    await expect(tab(page, "Workout")).toBeVisible();
    await expect(page).toHaveURL(/\/workout$/);
  });
});
