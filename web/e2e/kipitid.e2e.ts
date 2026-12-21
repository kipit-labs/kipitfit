import type { Page } from "@playwright/test";

import { CONNECTED_APP, KIPITID_PORT } from "../playwright.config";
import { expect, navTo, tab, test } from "./fixtures";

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
    await expect(requests).toContainText("Cy · not on kipitfit yet", { timeout: 1000 });
  }).toPass();
  const link = await page.getByRole("main").getByText(/\/users\/[0-9A-Z]{26}$/).innerText();

  // Bo, on kipitfit, asks Ana with her link; she sees it as soon as she looks.
  await signIn(bo, "Bo");
  await friends(bo);
  await bo.getByLabel("Profile link or ID").fill(link);
  await bo.getByRole("button", { name: "Add friend" }).click();
  await expect(bo.getByRole("list", { name: "Sent" })).toContainText("Ana");
  await page.reload();
  await requests.getByRole("listitem").filter({ hasText: "Bo" }).getByRole("button", { name: "Accept" }).click();
  await expect(page.getByRole("list", { name: "1 friend" })).toContainText("Bo");
  await bo.reload();
  await expect(bo.getByRole("list", { name: "1 friend" })).toContainText("Ana");

  // Her profile is kipitid's: Settings link to its account page instead of a form, and keep kipitfit's own.
  await tab(page, "Settings").click();
  await expect(page.getByRole("link", { name: /^Profile and account/ })).toHaveAttribute("href", `${kipitid}/account?from=kipitfit`);
  await expect(page.getByLabel("Name")).toHaveCount(0);
  await expect(page.getByRole("radio", { name: "lb" })).toHaveCount(0);
  const kudos = page.getByRole("switch", { name: "Kudos on my workouts" });
  await kudos.click();
  await expect(kudos).not.toBeChecked();
  await page.reload();
  await expect(kudos).not.toBeChecked();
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
