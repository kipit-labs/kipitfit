import { ADMIN, expect, inviteLink, navTo, openMore, PASSWORD, tab, test } from "./fixtures";
import { linkIn, mailTo } from "./mail";
import { withAuthenticator } from "./passkey";

test("a member joins through an invite, signs out and back in", async ({ page, account }) => {
  await tab(page, "Settings").click();
  await expect(page.getByLabel("Name")).toHaveValue(account.name);
  await page.getByRole("button", { name: "Sign out" }).click();

  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill("not the password");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("alert")).toHaveText("Wrong email or password.");

  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in" }).click();
  // Back where the member signed out.
  await expect(page.getByRole("heading", { name: "Settings" })).toBeVisible();
});

test("an invite link works once", async ({ page, baseURL }) => {
  const link = await inviteLink(baseURL, `e2e-${crypto.randomUUID()}@e2e.test`);
  await page.goto(link);
  await page.getByLabel("Name").fill("Bo");
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(tab(page, "Workout")).toBeVisible();

  await page.context().clearCookies();
  await page.goto(link);
  await page.getByLabel("Name").fill("Eve");
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(tab(page, "Workout")).toHaveCount(0);
});

test("anyone signs up when registration is on", async ({ page }) => {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto("/");
  await page.getByRole("link", { name: "Create one" }).click();
  await expect(page.getByRole("heading", { name: "Create your account" })).toBeVisible();
  await page.getByLabel("Name").fill("Zoé");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  await expect(page).toHaveURL(/\/workout$/);

  // The same email again is refused.
  await page.context().clearCookies();
  await page.goto("/register");
  await page.getByLabel("Name").fill("Eve");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByRole("alert")).toHaveText("An account already uses this email.");
  await page.getByRole("link", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
});

test("the profile keeps its weight unit", async ({ page, account: _ }) => {
  await tab(page, "Settings").click();
  await page.getByRole("radio", { name: "lb" }).click();
  await expect(page.getByRole("radio", { name: "lb" })).toBeChecked();
  await page.reload();
  await expect(page.getByRole("radio", { name: "lb" })).toBeChecked();
});

// The admin makes a member admin on the Admin page; the member then has it too.
test("an admin makes a member admin", async ({ page, account, guest: admin, phone }) => {
  await tab(page, "Settings").click();
  await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();
  // No Admin for a member: not in the nav (on phones, under More), not on Settings.
  if (phone) await openMore(page);
  await expect(page.getByRole("link", { name: /^Admin/ })).toHaveCount(0);
  if (phone) await page.keyboard.press("Escape");
  // The address leads a member back to Settings.
  await page.goto("/admin");
  await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();

  await admin.goto("/");
  await admin.getByLabel("Email").fill(ADMIN);
  await admin.getByLabel("Password").fill(PASSWORD);
  await admin.getByRole("button", { name: "Sign in" }).click();
  await navTo(admin, "Admin");
  const row = admin.getByRole("list", { name: "Members" }).getByRole("listitem").filter({ hasText: account.email });
  await row.getByRole("button", { name: "Make admin" }).click();
  await admin.getByRole("alertdialog", { name: "Make Ana admin?" }).getByRole("button", { name: "Make admin" }).click();
  await expect(admin.getByText("Ana is now admin.")).toBeVisible();
  await expect(row.getByText("Admin", { exact: true })).toBeVisible();

  await page.reload();
  await navTo(page, "Admin");
  await expect(page.getByRole("list", { name: "Members" })).toBeVisible();

  // Her first invite goes out by email; the link shows too.
  const cy = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.getByLabel("Email").fill(cy);
  await page.getByRole("button", { name: "Invite", exact: true }).click();
  await expect(page.getByText(`Emailed to ${cy}. The link, shown only now:`)).toBeVisible();
  const mail = await mailTo(cy);
  expect(mail).toContain("Ana invites you to train together on kipitfit.");
  await expect(page.getByText(linkIn(mail).href, { exact: true })).toBeVisible();
});

// A member deletes their account from Me, with their password, and is signed out. (Wrong passwords are the API
// tests': here they'd count against the shared IP's sign-in attempts.)
test("a member deletes their account", async ({ page, account: _ }) => {
  await tab(page, "Settings").click();
  await page.getByRole("button", { name: "Delete my account" }).click();
  const dialog = page.getByRole("dialog", { name: "Delete your account?" });
  await dialog.getByLabel("Password").fill(PASSWORD);
  await dialog.getByRole("button", { name: "Delete forever" }).click();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  expect((await page.request.get("/api/me")).status()).toBe(401);
});

test("a member signs out a device they no longer use", async ({ page, account, guest: other }) => {
  // Ana also signs in on another browser.
  const signIn = async () => {
    await other.goto("/");
    await other.getByLabel("Email").fill(account.email);
    await other.getByLabel("Password").fill(PASSWORD);
    await other.getByRole("button", { name: "Sign in" }).click();
    await expect(tab(other, "Workout")).toBeVisible();
  };
  await signIn();

  await tab(page, "Settings").click();
  const devices = page.getByRole("list", { name: "Signed-in devices" });
  await expect(devices.getByRole("listitem")).toHaveCount(2);
  await expect(devices.getByRole("listitem").filter({ hasText: "This device" })).toContainText(/^(Chrome|Safari) on \w+Last active /);
  await devices.getByRole("button", { name: /^Sign out: (Chrome|Safari) on / }).click();
  await expect(page.getByText(/^Signed out of (Chrome|Safari) on /)).toBeVisible();
  await expect(devices.getByRole("listitem")).toHaveCount(1);
  await other.reload();
  await expect(other.getByRole("heading", { name: "Sign in" })).toBeVisible();

  // Back in there, then out of everywhere but here.
  await signIn();
  await page.reload();
  await expect(devices.getByRole("listitem")).toHaveCount(2);
  await page.getByRole("button", { name: "Sign out everywhere else" }).click();
  await expect(page.getByText("Signed out everywhere else")).toBeVisible();
  await expect(devices.getByRole("listitem")).toHaveCount(1);
  await expect(page.getByRole("button", { name: "Sign out everywhere else" })).toHaveCount(0);
  expect((await other.request.get("/api/me")).status()).toBe(401);
});

test("a member adds a passkey and signs in with it alone", async ({ page, context, baseURL, account }) => {
  await withAuthenticator(context, new URL(baseURL!).origin);
  await page.reload();
  await tab(page, "Settings").click();
  await expect(page.getByText("No passkeys yet.")).toBeVisible();
  await page.getByRole("button", { name: "Add a passkey" }).click();
  const dialog = page.getByRole("dialog", { name: "Add a passkey" });
  await dialog.getByLabel("Name").fill("Ana's phone");
  await dialog.getByLabel("Password").fill(PASSWORD);
  await dialog.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByText("Passkey “Ana's phone” added")).toBeVisible();
  const passkeys = page.getByRole("list", { name: "Passkeys" });
  await expect(passkeys).toContainText("Never used");

  // Signed out, she needs no email: the browser offers the passkey.
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await page.getByRole("button", { name: "Use a passkey" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  await tab(page, "Settings").click();
  await expect(page.getByLabel("Name")).toHaveValue(account.name);
  await expect(passkeys).toContainText("Last used");

  await passkeys.getByRole("button", { name: "Remove: Ana's phone" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Remove" }).click();
  await expect(page.getByText("Passkey removed")).toBeVisible();
  await expect(page.getByText("No passkeys yet.")).toBeVisible();
});

test("a member who forgot the password sets a new one from the emailed link", async ({ page, account }) => {
  await tab(page, "Settings").click();
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await page.getByRole("link", { name: "Forgot password?" }).click();
  await expect(page.getByRole("heading", { name: "Reset your password" })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByRole("button", { name: "Email me a link" }).click();
  await expect(page.getByRole("status")).toHaveText(`If an account uses ${account.email}, a link is on its way. It works for an hour.`);

  const mail = await mailTo(account.email);
  expect(mail).toContain(`Hello ${account.name},`);
  const link = linkIn(mail);
  await page.goto(link.pathname + link.search);
  await expect(page.getByRole("heading", { name: "Choose a new password" })).toBeVisible();
  await page.getByLabel("Password").fill("a brand new password");
  await page.getByRole("button", { name: "Save and sign in" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
});
