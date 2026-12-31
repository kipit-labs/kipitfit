import { readFileSync } from "node:fs";
import { test as base, expect, request, type APIRequestContext, type Browser, type BrowserContext, type Page } from "@playwright/test";

import { totp } from "./totp";

export { expect };

export const PASSWORD = "correct horse battery";
export const ADMIN = "admin@e2e.test";
/** The admin's session, made once by global-setup.ts with its authenticator app; its secret is beside it. */
export const ADMIN_STATE = "e2e-auth/admin.json";

// Every uncaught error in a page fails the test that caused it. Except one: WebKit reports each request still in
// flight when a test navigates away (page.goto) as "… due to access control checks", same-origin ones included.
// shortcut: matched by message; revisit if a Playwright or WebKit update changes the wording.
const cancelledByNavigation = /due to access control checks\.$/;

/**
 * The admin's API session, global-setup's: no sign-in per test. Admin routes want the second factor passed within
 * the last minutes; past that, it passes again. Every test shares the session, so a code another test just used
 * (code_used) passed it too.
 */
export async function adminAPI(baseURL: string | undefined): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL, storageState: ADMIN_STATE });
  const { adminAccess } = await (await api.get("/api/auth/state")).json();
  if (adminAccess) await api.post("/api/me/mfa", { data: { code: totp(readFileSync(`${ADMIN_STATE}.secret`, "utf8")) } });
  return api;
}

/** An invite link, the way the admin shares it: its token is in the hash. */
export async function inviteLink(baseURL: string | undefined, email: string): Promise<string> {
  const api = await adminAPI(baseURL);
  const res = await api.post("/api/admin/invites", { data: { email, send: false } });
  expect(res.ok(), "invite").toBeTruthy();
  const url = new URL((await res.json()).link);
  await api.dispose();
  return url.pathname + url.search + url.hash;
}

type Account = { email: string; name: string };

type Fixtures = {
  /** A fresh account, joined through an invite link in the UI and signed in on page. */
  account: Account;
  /** A second fresh account, Bo, signed in on its own page in its own browser context. */
  friend: Page;
  /** A signed-out page in its own browser context, as someone opening a shared link. */
  guest: Page;
  /** The admin, signed in on its own page in its own browser context. */
  admin: Page;
  /** Whether the project runs at phone size. */
  phone: boolean;
};

export const test = base.extend<Fixtures & { errors: string[] }>({
  // Each test signs in from an address of its own: failed sign-ins count per address, and signing in doesn't clear
  // them, so the suite's wrong passwords would add up to the limit.
  extraHTTPHeaders: async ({}, use) => use({ "X-Real-IP": `10.${[...crypto.getRandomValues(new Uint8Array(3))].join(".")}` }),
  errors: async ({}, use) => {
    const errors: string[] = [];
    await use(errors);
    expect(errors, "uncaught errors in the page").toEqual([]);
  },
  context: async ({ context }, use) => {
    await offline(context);
    await use(context);
  },
  page: async ({ page, errors }, use) => {
    watch(page, errors);
    await use(page);
  },
  friend: async ({ browser, baseURL, errors, isMobile }, use) => {
    const page = await newPage(browser, baseURL, errors, isMobile);
    await join(page, baseURL, "Bo");
    await use(page);
    await page.context().close();
  },
  guest: async ({ browser, baseURL, errors, isMobile }, use) => {
    const page = await newPage(browser, baseURL, errors, isMobile);
    await use(page);
    await page.context().close();
  },
  admin: async ({ browser, baseURL, errors, isMobile }, use) => {
    // The session as adminAPI leaves it: its second factor passed.
    await (await adminAPI(baseURL)).dispose();
    const page = await newPage(browser, baseURL, errors, isMobile, ADMIN_STATE);
    await use(page);
    await page.context().close();
  },
  phone: async ({ isMobile }, use) => use(isMobile),
  account: async ({ page, baseURL }, use) => {
    await use(await join(page, baseURL, "Ana"));
  },
});

/** A page in a browser context of its own, the size of the project's. */
async function newPage(browser: Browser, baseURL: string | undefined, errors: string[], isMobile: boolean, storageState?: string): Promise<Page> {
  const context = await browser.newContext({ baseURL, isMobile, viewport: isMobile ? { width: 390, height: 844 } : undefined, storageState });
  await offline(context);
  const page = await context.newPage();
  watch(page, errors);
  return page;
}

// Tests stay offline: kipitfit calls no outside service, and nothing may start to.
async function offline(context: BrowserContext) {
  await context.route(
    (url) => url.hostname !== "localhost",
    (route) => route.fulfill({ status: 404, body: "" }),
  );
}

function watch(page: Page, errors: string[]) {
  page.on("pageerror", (e) => {
    if (!cancelledByNavigation.test(e.message)) errors.push(e.message);
  });
}

/** Joins with a fresh account through an invite link, signed in on page. */
async function join(page: Page, baseURL: string | undefined, name: string): Promise<Account> {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto(await inviteLink(baseURL, email));
  await page.getByLabel("Name").fill(name);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  return { email, name };
}

const phoneSize = (page: Page) => page.viewportSize()!.width < 768;

/** The app's nav landmark, AppShell's: the bottom tab bar on phones, the sidebar from md. */
export const mainNav = (page: Page, navLabel = "Main") => page.getByRole("navigation", { name: navLabel, exact: true });

/** A tab: on phones the bottom tab bar's, from md the sidebar's entry of that name. */
export function tab(page: Page, name: "Feed" | "Workout" | "History" | "Stats") {
  return mainNav(page).getByRole("link", { name, exact: true });
}

/** Where phones reach the pages that are no tab, besides More: the tab, then the link on its page. */
const phoneWays: Record<string, [tab: string, link: string]> = {
  Exercises: ["Workout", "Exercise library"],
  Programs: ["Workout", "Programs"],
  Body: ["Stats", "Body"],
  Friends: ["Feed", "Friends"],
  Exercices: ["Séance", "Bibliothèque d'exercices"],
  Amis: ["Fil", "Amis"],
};

/** Goes to any entry of the app's nav: from md in the sidebar, on phones in the tab bar, from a tab's page or in More. */
export async function navTo(page: Page, name: string, navLabel = "Main") {
  const nav = mainNav(page, navLabel);
  // The nav first: isVisible doesn't wait, and a page still loading has none yet.
  await expect(nav.getByRole("link").first()).toBeVisible();
  const link = nav.getByRole("link", { name, exact: true });
  if (await link.isVisible()) return link.click();
  if (!phoneSize(page)) {
    // The setup pages' groups are folded.
    const folded = nav.getByRole("button", { expanded: false });
    while (await folded.count()) await folded.first().click();
    return link.click();
  }
  const way = phoneWays[name];
  if (way) {
    await nav.getByRole("link", { name: way[0], exact: true }).click();
    // A card's link reads its description too, the friends' its waiting requests.
    return page.getByRole("main").getByRole("link", { name: new RegExp(`^${way[1]}`) }).click();
  }
  await nav.getByRole("button", { name: "More" }).click();
  await page.getByRole("dialog").getByRole("link", { name, exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

/** Opens the account page from the menu under the person's name, on phones at the bottom of More. */
export async function openAccount(page: Page) {
  await expect(tab(page, "Workout")).toBeVisible();
  if (phoneSize(page)) await mainNav(page).getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: /, account menu$/ }).click();
  await page.getByRole("menuitem", { name: "Account" }).click();
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
}

/** Adds one exercise through the picker, the routine editor's or the live workout's. */
export async function addExercise(page: Page, name: string, muscle: string) {
  await page.getByRole("button", { name: "Add exercises" }).click();
  const picker = page.getByRole("dialog", { name: "Add exercises" });
  await picker.getByRole("searchbox", { name: "Search exercises" }).fill(name);
  await picker.getByRole("button", { name: new RegExp(`^${name} ${muscle} `) }).click();
  await picker.getByRole("button", { name: "Add 1 exercise" }).click();
  await expect(picker).toBeHidden();
}
