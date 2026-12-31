import type { Page } from "@playwright/test";

import { expect, navTo, openAccount, PASSWORD, tab, test } from "./fixtures";
import { withAuthenticator } from "./passkey";

// Signing in at the provider (e2e/oidc.mjs, a fake kipitid), next to passwords.
const provider = /^Continue with localhost:\d+$/;
// No service worker: it would answer the requests page.route changes.
test.use({ serviceWorkers: "block" });

test("a member signs in with kipitid, is admin by its groups, and signing out signs out of kipitid", async ({ page }) => {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto("/login");
  await page.getByRole("link", { name: provider }).click();
  await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Name").fill("Ana");
  await page.getByLabel("Admin of kipitfit").check();
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(tab(page, "Workout")).toBeVisible();
  await openAccount(page);
  await expect(page.getByRole("group", { name: "Name", exact: true })).toContainText("Ana");
  // kipitid's admins sign in there with a second factor: the admin pages open at once.
  await navTo(page, "People");
  await expect(page.getByRole("heading", { name: "People", level: 1 })).toBeVisible();

  await openAccount(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  // kipitid sends the browser back to "/", the home page for the signed out.
  await signInLink(page).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  // Signed out of kipitid too: it asks who signs in again.
  await page.getByRole("link", { name: provider }).click();
  await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
  await page.getByLabel("Email").fill(email);
  await page.getByRole("button", { name: "Sign in" }).click();
  await openAccount(page);
  // The same account, no longer admin: kipitid's groups decide at each sign-in.
  await expect(page.getByRole("group", { name: "Name", exact: true })).toContainText("Ana");
  await page.goto("/admin");
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "People", level: 1 })).toHaveCount(0);
});

/** The home page's way in. */
const signInLink = (page: Page) => page.getByRole("navigation", { name: "Account" }).getByRole("link", { name: "Sign in", exact: true });

/** Signs in at the fake kipitid as email, from the sign-in page. */
async function signInAtProvider(page: Page, email: string) {
  await page.getByRole("link", { name: provider }).click();
  await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
  await page.getByLabel("Email").fill(email);
  await page.getByRole("button", { name: "Sign in" }).click();
}

/** What the account page says of an account kipitid signs in: its password and second factors are there. */
const atProvider = (page: Page) => page.getByText(/^You sign in with localhost:\d+: your password, passkeys and authenticator app are there\.$/);

test("an account made before kipitid links to it with its password, once", async ({ page, account }) => {
  await openAccount(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await signInAtProvider(page, account.email);
  await expect(page.getByRole("heading", { name: "Link your existing account" })).toBeVisible();
  await expect(page.getByText(account.email)).toBeVisible();
  await page.getByLabel("Password").fill("not my password");
  await page.getByRole("button", { name: "Link account" }).click();
  await expect(page.getByRole("alert")).toHaveText("That isn't this account's password.");
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Link account" }).click();

  // The same account, now kipitid's: its password and passkeys are there.
  await openAccount(page);
  await expect(page.getByRole("group", { name: "Name", exact: true })).toContainText(account.name);
  await openAccount(page);
  await expect(atProvider(page)).toBeVisible();
  expect((await page.request.post("/api/auth/login", { data: { email: account.email, password: PASSWORD } })).ok()).toBe(false);

  // Signed out of kipitid too, it signs in there as the same account at once.
  await openAccount(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await signInLink(page).click();
  await signInAtProvider(page, account.email);
  await openAccount(page);
  await expect(page.getByRole("group", { name: "Name", exact: true })).toContainText(account.name);
});

test("an account made before kipitid links with its passkey", async ({ page, context, baseURL, account }) => {
  await withAuthenticator(context, new URL(baseURL!).origin);
  await page.reload();
  await openAccount(page);
  await page.getByRole("button", { name: "Add a passkey" }).click();
  const dialog = page.getByRole("dialog", { name: "Add a passkey" });
  await dialog.getByLabel("Name").fill("Ana's phone");
  await dialog.getByLabel("Password").fill(PASSWORD);
  await dialog.getByRole("button", { name: "Add a passkey" }).click();
  await page.getByRole("button", { name: "I saved them" }).click();
  await expect(page.getByRole("list", { name: "Passkeys" })).toContainText("Ana's phone");

  await openAccount(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  // As with local login off: no passkey sign-in, yet the link page offers the account's passkey.
  await page.route("**/api/auth/state", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), localOff: true, passkeys: false } });
  });
  await signInAtProvider(page, account.email);
  await page.getByRole("button", { name: "Link with a passkey" }).click();
  await openAccount(page);
  await expect(page.getByRole("group", { name: "Name", exact: true })).toContainText(account.name);
  await openAccount(page);
  await expect(atProvider(page)).toBeVisible();
});

// A failed sign-in at the provider lands on the sign-in page with its code, which the page says in words.
test("a failed sign-in at kipitid says what went wrong", async ({ page }) => {
  await page.goto("/?external_error=oidc_expired");
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await expect(page.getByRole("alert")).toHaveText("This sign-in expired or was started in another browser: start again.");
});

test("not linking leaves the account as it was", async ({ page, account }) => {
  await openAccount(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await signInAtProvider(page, account.email);
  await page.getByRole("button", { name: "Don't link, cancel" }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(tab(page, "Workout")).toBeVisible();
});

test("an account kipitid made keeps its passkeys there and leaves kipitfit after signing in again", async ({ page }) => {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto("/login");
  await page.getByRole("link", { name: provider }).click();
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Signed in an hour ago").check();
  await page.getByRole("button", { name: "Sign in" }).click();
  await openAccount(page);
  await expect(atProvider(page)).toBeVisible();
  await expect(page.getByRole("button", { name: "Add a passkey" })).toHaveCount(0);

  // Leaving takes what's on kipitfit; the account and its friends stay at kipitid.
  await expect(page.getByText(/^What you logged on kipitfit goes for good: workouts, routines, exercises, measurements, kudos and comments\. Your localhost:\d+ account stays\.$/)).toBeVisible();
  // The sign-in at kipitid is an hour old: leaving asks for a fresh one, which lands back here.
  await page.getByRole("button", { name: "Leave kipitfit", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Leave kipitfit?" });
  await expect(dialog).toContainText("Your workouts, routines, exercises, measurements, kudos and comments on kipitfit go");
  await expect(dialog).not.toContainText("friends");
  await dialog.getByRole("button", { name: "Leave kipitfit for good" }).click();
  await expect(page.getByRole("alert")).toHaveText("Sign in again at the provider first.");
  await page.getByRole("link", { name: /^Sign in again at localhost:\d+$/ }).click();
  await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
  await page.getByLabel("Email").fill(email);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/settings$/);
  await page.getByRole("button", { name: "Leave kipitfit", exact: true }).click();
  await page.getByRole("button", { name: "Leave kipitfit for good" }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
});

test("an admin bans someone kipitid signs in from kipitfit alone, and leaves their password and role to kipitid", async ({ page, admin }) => {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto("/login");
  await signInAtProvider(page, email);
  await expect(tab(page, "Workout")).toBeVisible();

  await admin.goto("/admin");
  await admin.getByPlaceholder("Search by name or email").fill(email);
  await admin.getByRole("button", { name: /^Actions for/ }).click();
  await expect(admin.getByRole("menuitem")).toHaveText(["Signed-in devices", "Ban from kipitfit", "Remove from kipitfit"]);
  await admin.getByRole("menuitem", { name: "Ban from kipitfit" }).click();
  const dialog = admin.getByRole("dialog");
  await expect(dialog).toContainText(/Their localhost:\d+ account and their other apps stay as they are\./);
  await dialog.getByLabel("Reason").fill("Spam");
  await dialog.getByRole("button", { name: "Ban" }).click();
  await expect(admin.getByText("Reason: Spam").filter({ visible: true })).toBeVisible();
  await page.reload();
  await expect(tab(page, "Workout")).toHaveCount(0);
});
