import type { Page } from "@playwright/test";

import { CONNECTED_APP, KIPITID_PORT } from "../playwright.config";
import { expect, navTo, openAccount, tab, test } from "./fixtures";

// The app connected to kipitid (e2e/oidc.mjs with its sync): people sign in there, friends and profiles are its.
test.use({ baseURL: CONNECTED_APP, serviceWorkers: "block" });

const kipitid = `http://localhost:${KIPITID_PORT}`;

const provider = /^Continue with localhost:\d+$/;

/** Opens path signed out, which goes straight to the fake kipitid, and signs in there as a new person called name;
 * returns their email. */
async function signIn(page: Page, name: string, path = "/login"): Promise<string> {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto(path);
  await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Name").fill(name);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  return email;
}

async function friends(page: Page) {
  await navTo(page, "Friends");
}

test("friends made through kipitid, with someone not on kipitfit yet", async ({ page, guest: bo, request }) => {
  const email = await signIn(page, "Ana");
  // Cy is on kipitid only: she asks Ana from another app, and kipitid's poke brings it.
  expect((await request.post(`${kipitid}/e2e/befriend`, { data: { name: "Cy", to: email } })).status()).toBe(204);
  await friends(page);
  const requests = page.getByRole("list", { name: "Requests" });
  await expect(async () => {
    await page.reload();
    await expect(requests).toContainText(/Cy.*Not on kipitfit yet/s, { timeout: 1000 });
  }).toPass();
  const link = await page.getByRole("main").getByText(/\/users\/[0-9A-Z]{26}$/).innerText();

  // Bo, on kipitfit, asks Ana with her link; she sees it as soon as she looks.
  await signIn(bo, "Bo");
  await friends(bo);
  await bo.getByLabel("Their profile link").fill(link);
  await bo.getByRole("button", { name: "Add friend" }).click();
  await expect(bo.getByRole("list", { name: "Sent" })).toContainText("Ana");
  await page.reload();
  await requests.getByRole("listitem").filter({ hasText: "Bo" }).getByRole("button", { name: "Accept" }).click();
  await expect(page.getByRole("list", { name: "1 friend" })).toContainText("Bo");
  await bo.reload();
  await expect(bo.getByRole("list", { name: "1 friend" })).toContainText("Ana");

  // Her profile is kipitid's: the account page shows it and links to its own to change it; the settings are kipitfit's.
  await openAccount(page);
  const profile = page.getByRole("region", { name: "Profile", exact: true });
  await expect(profile.getByRole("group", { name: "Name" })).toContainText("Ana");
  await expect(profile.getByText(/^localhost:\d+ keeps your name, language and weight unit, for all your apps: change them there\.$/)).toBeVisible();
  await expect(profile.getByRole("link", { name: /^Open your localhost/ })).toHaveAttribute("href", `${kipitid}/account?from=kipitfit`);
  await expect(profile.getByRole("textbox")).toHaveCount(0);
  await expect(page.getByText(/Your name, language and friends stay there too/)).toBeVisible();
  await navTo(page, "Training");
  await expect(page.getByRole("switch", { name: "Suggest the next weight" })).toBeVisible();
  await expect(page.getByRole("radio", { name: "lb" })).toHaveCount(0);
  await navTo(page, "Notifications");
  const kudos = page.getByRole("switch", { name: "Kudos on my workouts" });
  await kudos.click();
  await expect(kudos).not.toBeChecked();
  await page.reload();
  await expect(kudos).not.toBeChecked();
});

test("shows kipitid's pictures, and blocks someone there", async ({ page, guest: bo, request }) => {
  const email = await signIn(page, "Ana");
  await friends(page);
  const link = await page.getByRole("main").getByText(/\/users\/[0-9A-Z]{26}$/).innerText();
  await signIn(bo, "Bo");
  expect((await request.post(`${kipitid}/e2e/picture`, { data: { email } })).status()).toBe(204);

  // Loaded, not the generated avatar's fallback; the server tells no one signed out.
  const picture = bo.getByRole("main").locator('img[src^="/api/social/people/"]');
  await expect(async () => {
    await bo.goto(new URL(link).pathname);
    await expect(picture).toBeVisible({ timeout: 1000 });
  }).toPass();
  expect(await picture.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
  const src = await picture.getAttribute("src");
  expect((await bo.request.get(src!)).headers()["content-type"]).toBe("image/jpeg");
  expect((await request.get(CONNECTED_APP + src)).status()).toBe(401);

  await bo.getByRole("button", { name: "Actions for Ana" }).click();
  await bo.getByRole("menuitem", { name: "Block" }).click();
  await bo.getByRole("alertdialog").getByRole("button", { name: "Block", exact: true }).click();
  await expect(bo.getByRole("button", { name: "Unblock" })).toBeVisible();
  await friends(bo);
  await expect(bo.getByRole("list", { name: "Blocked" })).toContainText("Ana");
  await bo.getByRole("button", { name: "Unblock" }).click();
  await expect(bo.getByRole("list", { name: "Blocked" })).toHaveCount(0);
});

test("follows who sees the workouts at kipitid, or keeps its own", async ({ page, request }) => {
  const email = await signIn(page, "Ana", "/settings");
  const atKipitid = async (visibility: string) =>
    expect((await request.post(`${kipitid}/e2e/visibility`, { data: { email, visibility } })).status()).toBe(204);
  const who = page.getByRole("group", { name: "Who sees your workouts" });
  const shows = (follow: string, check: () => Promise<void>) =>
    expect(async () => {
      await page.reload();
      await expect(who.getByRole("switch", { name: `Same as kipitid (${follow})` })).toBeVisible({ timeout: 1000 });
      await check();
    }).toPass();
  // Once the first sync came.
  await shows("Friends", () => expect(who.getByRole("switch")).toBeChecked({ timeout: 1000 }));
  await expect(who.getByRole("radio")).toHaveCount(0);
  await atKipitid("private");
  await shows("Only me", () => expect(who.getByText("Nobody else sees your workouts.")).toBeVisible({ timeout: 1000 }));

  // Its own from here on, whatever kipitid says.
  await who.getByRole("switch").click();
  await who.getByRole("radio", { name: "Friends" }).click();
  await expect(who.getByText("kipitfit has its own setting.", { exact: false })).toBeVisible();
  await atKipitid("public");
  await shows("Everyone", () => expect(who.getByRole("radio", { name: "Friends" })).toBeChecked({ timeout: 1000 }));
  await who.getByRole("switch").click();
  await expect(who.getByText("Anyone with a link to your profile or a workout sees it.")).toBeVisible();
});

test("goes straight to kipitid and back to the page, but not right after signing out or leaving", async ({ page, guest }) => {
  await signIn(page, "Ana", "/settings");
  await expect(page).toHaveURL(`${CONNECTED_APP}/settings`);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  // Back from kipitid on the home page, whose Sign in doesn't go straight there either.
  await page.getByRole("navigation", { name: "Account" }).getByRole("link", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("link", { name: provider })).toBeVisible();

  // kipitid still has Bo's session: going there at once would make the account again.
  await signIn(guest, "Bo", "/settings");
  // As 30 seconds later: only leaving may keep the page from going there.
  await guest.evaluate(() => sessionStorage.clear());
  await guest.getByRole("button", { name: "Leave kipitfit", exact: true }).click();
  await guest.getByRole("button", { name: "Leave kipitfit for good" }).click();
  await expect(guest.getByRole("link", { name: provider })).toBeVisible();
});

test("the admin pages lead to kipitid's for the accounts it holds", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("Email").fill(`e2e-${crypto.randomUUID()}@e2e.test`);
  await page.getByLabel("Admin of kipitfit").check();
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  await page.goto("/admin");
  await expect(page.getByRole("heading", { name: "People", level: 1 })).toBeVisible();
  await expect(page.getByRole("link", { name: /^Manage accounts at localhost:\d+/ })).toHaveAttribute("href", `${kipitid}/admin`);
});

test("someone banned at kipitid shows as banned, for kipitid alone to lift", async ({ page, guest: bo, request }) => {
  const email = await signIn(bo, "Bo");
  await page.goto("/login");
  await page.getByLabel("Email").fill(`e2e-${crypto.randomUUID()}@e2e.test`);
  await page.getByLabel("Admin of kipitfit").check();
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  expect((await request.post(`${kipitid}/e2e/ban`, { data: { email } })).status()).toBe(204);

  const row = page.getByRole("row").or(page.getByRole("listitem")).filter({ hasText: email });
  await expect(async () => {
    await page.goto("/admin");
    await page.getByPlaceholder("Search by name or email").fill(email);
    await expect(row).toContainText(/Banned at localhost:\d+/, { timeout: 1000 });
  }).toPass();
  await row.getByRole("button", { name: "Actions for Bo" }).click();
  await expect(page.getByRole("menuitem")).toHaveText(["Signed-in devices", "Ban from kipitfit", "Remove from kipitfit"]);
});
