import { ADMIN, expect, tab, test } from "./fixtures";

// Signing in at the provider (e2e/oidc.mjs, a fake kipitid), next to passwords.
const provider = /^Sign in with localhost:\d+$/;

test("a member signs in with kipitid, is admin by its groups, and signing out signs out of kipitid", async ({ page }) => {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto("/");
  await page.getByRole("link", { name: provider }).click();
  await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Name").fill("Ana");
  await page.getByLabel("Admin of kipitfit").check();
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(tab(page, "Workout")).toBeVisible();
  await tab(page, "Me").click();
  await expect(page.getByLabel("Name")).toHaveValue("Ana");
  await expect(page.getByText("Members", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  // Signed out of kipitid too: it asks who signs in again.
  await page.getByRole("link", { name: provider }).click();
  await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
  await page.getByLabel("Email").fill(email);
  await page.getByRole("button", { name: "Sign in" }).click();
  await tab(page, "Me").click();
  // The same account, no longer admin: kipitid's groups decide at each sign-in.
  await expect(page.getByLabel("Name")).toHaveValue("Ana");
  await expect(page.getByText("Members", { exact: true })).toHaveCount(0);
});

test("kipitid's sign-in with the email of an account made here is refused", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: provider }).click();
  await page.getByLabel("Email").fill(ADMIN);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("alert")).toHaveText("An account with this email already exists here.");
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
});
