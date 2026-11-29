import type { Page } from "@playwright/test";

import { CONNECTED_APP, KIPITID_PORT } from "../playwright.config";
import { expect, tab, test } from "./fixtures";

// The app connected to kipitid (e2e/oidc.mjs with its sync): people sign in there, friends and profiles are its.
test.use({ baseURL: CONNECTED_APP, serviceWorkers: "block" });

const kipitid = `http://localhost:${KIPITID_PORT}`;

/** Signs in at the fake kipitid as a new person called name, from the sign-in page; returns their email. */
async function signIn(page: Page, name: string): Promise<string> {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto("/");
  await page.getByRole("link", { name: /^Sign in with localhost:\d+$/ }).click();
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Name").fill(name);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  return email;
}

async function friends(page: Page) {
  await tab(page, "Me").click();
  await page.getByRole("link", { name: /^Friends/ }).click();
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

  // Her settings are kipitid's: they come back from it.
  await tab(page, "Me").click();
  await page.getByRole("radio", { name: "lb" }).click();
  await expect(page.getByRole("radio", { name: "lb" })).toBeChecked();
  await page.reload();
  await expect(page.getByRole("radio", { name: "lb" })).toBeChecked();
});
