import { expect, inviteLink, navTo, openMore, PASSWORD, tab, test } from "./fixtures";
import { linkIn, mailTo } from "./mail";
import { withAuthenticator } from "./passkey";
import { totp } from "./totp";

test("a member joins through an invite, signs out and back in", async ({ page, account }) => {
  await tab(page, "Settings").click();
  await expect(page.getByLabel("Name")).toHaveValue(account.name);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();

  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill("not the password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("alert")).toHaveText("Wrong email or password.");

  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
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
  await expect(page.getByRole("heading", { name: "This invite doesn't work" })).toBeVisible();
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(tab(page, "Workout")).toHaveCount(0);
});

// An invite opened on a device signed in to another account makes the invited account and signs in with it.
test("an invite link opened while signed in makes that account", async ({ page, baseURL, account }) => {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto(await inviteLink(baseURL, email));
  await expect(page.getByRole("heading", { name: "You're invited" })).toBeVisible();
  await page.getByLabel("Name", { exact: true }).fill("Bo");
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  const state = await (await page.request.get("/api/auth/state")).json();
  expect(state.user.email).not.toBe(account.email);
  expect(state.user.email).toBe(email);
});

// Invite and reset links emailed before the accounts package carried the token in ?token=: they still open.
test("an invite link from before still works", async ({ page, baseURL }) => {
  const link = new URL(await inviteLink(baseURL, `e2e-${crypto.randomUUID()}@e2e.test`), "http://kipitfit");
  await page.goto(`/invite?token=${new URLSearchParams(link.hash.slice(1)).get("token")}`);
  await page.getByLabel("Name").fill("Bo");
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
});

// With email on, signing up mails a link: the account is made once it's opened.
test("anyone signs up when registration is on", async ({ page }) => {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto("/login");
  await page.getByRole("link", { name: "Create one" }).click();
  await expect(page.getByRole("heading", { name: "Create your account" })).toBeVisible();
  await page.getByLabel("Name").fill("Zoé");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByRole("status")).toHaveText(`A link to finish your account is on its way to ${email}. It works for a day.`);

  const link = linkIn(await mailTo(email));
  await page.goto(link.pathname + link.search + link.hash);
  await expect(page.getByRole("heading", { name: "Confirm your email" })).toBeVisible();
  await page.getByRole("button", { name: "Confirm and sign in" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  await expect(page).toHaveURL(/\/workout$/);
});

// The emailed link may be opened on a device signed in to another account: it still makes the account and signs in
// with it.
test("a sign-up link opened while signed in makes that account", async ({ page, account }) => {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  const sent = await page.request.post("/api/auth/register", { data: { email, name: "Zoé", password: PASSWORD } });
  expect(sent.ok()).toBe(true);

  const link = linkIn(await mailTo(email));
  await page.goto(link.pathname + link.search + link.hash);
  await expect(page.getByRole("heading", { name: "Confirm your email" })).toBeVisible();
  await page.getByRole("button", { name: "Confirm and sign in" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  const state = await (await page.request.get("/api/auth/state")).json();
  expect(state.user.email).not.toBe(account.email);
  expect(state.user.email).toBe(email);
});

test("the profile keeps its weight unit", async ({ page, account: _ }) => {
  await tab(page, "Settings").click();
  await page.getByRole("radio", { name: "lb" }).click();
  await expect(page.getByRole("radio", { name: "lb" })).toBeChecked();
  await page.reload();
  await expect(page.getByRole("radio", { name: "lb" })).toBeChecked();
});

// The admin makes a member admin on the Admin page; the member then needs a second factor to open it.
test("an admin makes a member admin", async ({ page, account, admin, phone }) => {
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
  await navTo(admin, "Admin");
  // Every test's member is an Ana: her email finds this one.
  await admin.getByRole("searchbox", { name: "Search by name or email" }).fill(account.email);
  await expect(admin.getByRole("status")).toHaveText("1 person");
  await admin.getByRole("button", { name: "Actions for Ana" }).click();
  await admin.getByRole("menuitem", { name: "Make admin" }).click();
  await admin.getByRole("dialog", { name: "Make Ana admin?" }).getByRole("button", { name: "Make admin" }).click();
  await expect(admin.getByText("Ana is now admin.")).toBeVisible();

  // An admin without a second factor is asked for one first.
  await page.reload();
  await navTo(page, "Admin");
  await expect(page.getByRole("heading", { name: "Admins need a second factor" })).toBeVisible();
  const { secret } = await (await page.request.post("/api/me/totp", { data: { password: PASSWORD } })).json();
  expect((await page.request.put("/api/me/totp", { data: { code: totp(secret) } })).ok()).toBe(true);
  await page.reload();
  await expect(page.getByRole("heading", { name: "People" })).toBeVisible();

  // Her first invite goes out by email; the link shows too.
  await page.getByRole("link", { name: "Invite someone" }).click();
  const cy = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.getByLabel("Email", { exact: true }).fill(cy);
  await page.getByRole("button", { name: "Invite", exact: true }).click();
  await expect(page.getByRole("status")).toHaveText(`Emailed to ${cy}. You can copy it too: it is shown only once.`);
  expect(linkIn(await mailTo(cy)).pathname).toBe("/invite");
});

// What happened to an account, from the People page: the log, filtered by a click, in both languages.
test("an admin reads the audit log", async ({ account, admin }) => {
  await admin.goto("/");
  await navTo(admin, "Admin");
  await admin.getByRole("link", { name: "Audit log" }).click();
  await expect(admin.getByRole("heading", { name: "Audit log", level: 1 })).toBeFocused();
  // A table where it has the room, else a list: one shows.
  const log = admin.getByRole("table", { name: "Audit log" }).or(admin.getByRole("region", { name: "Audit log" }));
  await log.getByRole("button", { name: account.email }).first().click();
  await expect(admin).toHaveURL(`/admin/audit?email=${encodeURIComponent(account.email)}`);
  await expect(log.getByRole("button", { name: "Invited", exact: true })).toBeVisible();
  for (const email of await log.getByRole("button", { name: /^e2e-/ }).allInnerTexts()) expect(email).toBe(account.email);

  await admin.evaluate(() => localStorage.setItem("lang", "fr"));
  await admin.context().addCookies([{ name: "lang", value: "fr", url: admin.url() }]);
  await admin.reload();
  await expect(admin.getByRole("heading", { name: "Journal d'audit", level: 1 })).toBeVisible();
});

// A member deletes their account from Settings, with their password, and is signed out. (Wrong passwords are the API
// tests': here they'd count against the shared IP's sign-in attempts.)
// From the members page, the admin signs a member out of their devices, which isn't a ban, then deletes the account.
test("an admin signs a member out everywhere and deletes the account", async ({ page, account, admin }) => {
  await admin.goto("/");
  await navTo(admin, "Admin");
  await admin.getByRole("searchbox", { name: "Search by name or email" }).fill(account.email);
  await expect(admin.getByRole("status")).toHaveText("1 person");
  await admin.getByRole("button", { name: "Actions for Ana" }).click();
  await admin.getByRole("menuitem", { name: "Signed-in devices" }).click();
  const devices = admin.getByRole("dialog", { name: "Where Ana is signed in" });
  await expect(devices.getByRole("list", { name: "Where Ana is signed in" }).getByRole("listitem")).toHaveCount(1);
  await devices.getByRole("button", { name: "Sign out everywhere" }).click();
  await expect(admin.getByText("Ana is signed out everywhere.")).toBeVisible();
  await expect(devices.getByText("Not signed in anywhere.")).toBeVisible();
  await admin.keyboard.press("Escape");
  await page.reload();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();

  await admin.getByRole("button", { name: "Actions for Ana" }).click();
  await admin.getByRole("menuitem", { name: "Delete account" }).click();
  await admin.getByRole("dialog", { name: "Delete Ana's account?" }).getByRole("button", { name: "Delete account" }).click();
  await expect(admin.getByText("Ana's account is deleted.")).toBeVisible();
  await expect(admin.getByText("Nobody matches.")).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("alert")).toBeVisible();
});

test("a member deletes their account", async ({ page, account: _ }) => {
  await tab(page, "Settings").click();
  await page.getByRole("button", { name: "Delete my account" }).click();
  const dialog = page.getByRole("dialog", { name: "Delete your account?" });
  // What goes is kipitfit's, with a nudge to export first.
  await expect(dialog).toContainText("Your workouts, routines, exercises, measurements, friends, kudos and comments go with it");
  await expect(dialog).toContainText("Export your data first");
  await dialog.getByLabel("Password").fill(PASSWORD);
  await dialog.getByRole("button", { name: "Delete forever" }).click();
  await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
  expect((await page.request.get("/api/me")).status()).toBe(401);
});

test("a member signs out a device they no longer use", async ({ page, account, guest: other }) => {
  // Ana also signs in on another device: the list groups a browser's sessions by device and address.
  await other.context().setExtraHTTPHeaders({ "X-Real-IP": "10.255.0.1" });
  const signIn = async () => {
    await other.goto("/login");
    await other.getByLabel("Email").fill(account.email);
    await other.getByLabel("Password").fill(PASSWORD);
    await other.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(tab(other, "Workout")).toBeVisible();
  };
  await signIn();

  await tab(page, "Settings").click();
  const devices = page.getByRole("list", { name: "Where you're signed in" });
  await expect(devices.getByRole("listitem")).toHaveCount(2);
  await expect(devices.getByRole("listitem").filter({ hasText: "This device" })).toHaveCount(1);
  await devices.getByRole("button", { name: /^Sign out / }).click();
  await expect(page.getByText("Signed out.")).toBeVisible();
  await expect(devices.getByRole("listitem")).toHaveCount(1);
  await other.reload();
  await expect(other.getByRole("heading", { name: "Sign in" })).toBeVisible();

  // Back in there, then out of everywhere but here.
  await signIn();
  await page.reload();
  await expect(devices.getByRole("listitem")).toHaveCount(2);
  await page.getByRole("button", { name: "Sign out the others" }).click();
  await expect(page.getByText("Your other sessions are signed out.")).toBeVisible();
  await expect(devices.getByRole("listitem")).toHaveCount(1);
  await expect(page.getByRole("button", { name: "Sign out the others" })).toHaveCount(0);
  expect((await other.request.get("/api/me")).status()).toBe(401);
});

test("a member adds a passkey and signs in with it alone", async ({ page, context, baseURL, account }) => {
  await withAuthenticator(context, new URL(baseURL!).origin);
  await page.reload();
  await tab(page, "Settings").click();
  await expect(page.getByText(/^No passkeys yet\./)).toBeVisible();
  await page.getByRole("button", { name: "Add a passkey" }).click();
  const dialog = page.getByRole("dialog", { name: "Add a passkey" });
  await dialog.getByLabel("Name").fill("Ana's phone");
  await dialog.getByLabel("Password").fill(PASSWORD);
  await dialog.getByRole("button", { name: "Add a passkey" }).click();
  // Her first second factor: recovery codes, shown once.
  await expect(page.getByRole("list", { name: "Recovery codes" }).getByRole("listitem").first()).toBeVisible();
  await page.getByRole("button", { name: "I saved them" }).click();
  const passkeys = page.getByRole("list", { name: "Passkeys" });
  await expect(passkeys).toContainText("never used");

  // Signed out, she needs no email: the browser offers the passkey.
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await page.getByRole("button", { name: "Sign in with a passkey" }).click();
  await expect(page.getByRole("heading", { name: "Settings" })).toBeVisible();
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue(account.name);
  await expect(passkeys).not.toContainText("never used");

  await passkeys.getByRole("button", { name: "Remove Ana's phone" }).click();
  const remove = page.getByRole("dialog", { name: "Remove the passkey Ana's phone?" });
  await remove.getByLabel("Password").fill(PASSWORD);
  await remove.getByRole("button", { name: "Remove" }).click();
  await expect(page.getByText("Passkey Ana's phone removed.")).toBeVisible();
  await expect(page.getByText(/^No passkeys yet\./)).toBeVisible();
});

test("a member who forgot the password sets a new one from the emailed link", async ({ page, account }) => {
  await tab(page, "Settings").click();
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await page.getByRole("link", { name: "Forgot your password?" }).click();
  await expect(page.getByRole("heading", { name: "Forgot your password?" })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByRole("button", { name: "Send the link" }).click();
  await expect(page.getByRole("status")).toHaveText(
    `If ${account.email} has an account, a link to choose a new password is on its way. It works for an hour.`,
  );

  const link = linkIn(await mailTo(account.email));
  await page.goto(link.pathname + link.search + link.hash);
  await expect(page.getByRole("heading", { name: "Choose a new password" })).toBeVisible();
  await page.getByLabel("New password").fill("a brand new password");
  await page.getByRole("button", { name: "Save and sign in" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
});

test("a reset link from before still works", async ({ page, account }) => {
  await tab(page, "Settings").click();
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await page.getByRole("link", { name: "Forgot your password?" }).click();
  await expect(page.getByRole("heading", { name: "Forgot your password?" })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByRole("button", { name: "Send the link" }).click();
  await expect(page.getByRole("status")).toBeVisible();
  const link = linkIn(await mailTo(account.email));
  await page.goto(`/reset?token=${new URLSearchParams(link.hash.slice(1)).get("token")}`);
  await page.getByLabel("New password").fill("a brand new password");
  await page.getByRole("button", { name: "Save and sign in" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
});

// The link is opened signed out: only the account that asked can use it, so it asks to sign in first.
test("a member changes their email from the link sent to the new one", async ({ page, account }) => {
  await tab(page, "Settings").click();
  await page.getByRole("button", { name: "Change email" }).click();
  const dialog = page.getByRole("dialog", { name: "Change email" });
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await dialog.getByLabel("New email").fill(email);
  await dialog.getByLabel("Password").fill(PASSWORD);
  await dialog.getByRole("button", { name: "Change email" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("status").filter({ hasText: email })).toBeVisible();

  const link = linkIn(await mailTo(email));
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await page.goto(link.pathname + link.search + link.hash);
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByText(account.email)).toBeVisible();
  await page.getByRole("button", { name: "Use this email" }).click();
  await expect(tab(page, "Workout")).toBeVisible();
  const state = await (await page.request.get("/api/auth/state")).json();
  expect(state.user.email).toBe(email);
});
