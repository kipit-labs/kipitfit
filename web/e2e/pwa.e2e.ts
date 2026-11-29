import { addExercise, expect, test } from "./fixtures";

// Gyms have bad signal: once opened, the installed app opens again without one, with the routines it last saw, and a
// workout trained offline is saved when the signal comes back.
test("the app opens and trains with no signal once it has been opened", async ({ page, context, account: _ }) => {
  await page.goto("/routines/new");
  await page.getByLabel("Routine name").fill("Leg day");
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByLabel("Weight, set 1").fill("100");
  await page.getByLabel("Reps, set 1").fill("5");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("button", { name: "Start routine" })).toBeVisible();

  // The service worker takes this page over, then keeps what the Workout tab shows.
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.goto("/workout");
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true);
  await expect(page.getByRole("link", { name: /^Leg day/ })).toBeVisible();

  await context.setOffline(true);
  await page.reload();
  await page.getByRole("button", { name: "Start routine" }).click();
  await page.getByRole("button", { name: "Set 1 done" }).click();
  await page.getByRole("button", { name: "Finish" }).click();
  await page.getByRole("dialog", { name: "Finish workout" }).getByRole("button", { name: "Save workout" }).click();
  await expect(page.getByText("Not saved yet: will retry when the connection is back.")).toBeVisible();

  await context.setOffline(false);
  await expect(page.getByText("Workout saved")).toBeVisible();
});

// At the gym the phone sits on a bench: the screen stays on while a workout runs, and sleeps again after.
test("the screen stays on during a workout", async ({ page, account: _ }) => {
  await page.addInitScript(() => {
    const w = window as unknown as { locks: string[] };
    w.locks = [];
    Object.defineProperty(navigator, "wakeLock", {
      value: {
        request: async () => {
          w.locks.push("on");
          return { release: async () => void w.locks.push("off") };
        },
      },
    });
  });
  const locks = () => page.evaluate(() => (window as unknown as { locks: string[] }).locks);
  await page.goto("/workout");
  await expect(page.getByRole("button", { name: "Start empty workout" })).toBeVisible();
  expect(await locks()).toEqual([]);
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await expect.poll(locks).toEqual(["on"]);
  await page.getByRole("button", { name: "Discard workout" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Discard" }).click();
  await expect.poll(locks).toEqual(["on", "off"]);
});

// A shared phone: what one account's pages showed doesn't outlive its sign-out.
test("signing out forgets the kept data", async ({ page, account: _ }) => {
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.goto("/workout");
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true);
  const kept = () => page.evaluate(async () => (await (await caches.open("api")).keys()).length);
  await expect.poll(kept).toBeGreaterThan(0);
  await page.getByRole("link", { name: "Me" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
  await expect.poll(kept).toBeLessThanOrEqual(1); // the signed-out state the sign-in page just asked for
  const urls = await page.evaluate(async () => (await (await caches.open("api")).keys()).map((r) => new URL(r.url).pathname));
  expect(urls.filter((u) => u !== "/api/auth/state")).toEqual([]);
});

// Installed, the app opens full screen from the home screen, and on iPhone only then gets push notifications.
test("Me invites to install the app", async ({ page, account: _, phone }) => {
  await page.getByRole("link", { name: "Me" }).click();
  const card = page.getByRole("region", { name: "Install the app" });
  if (phone) {
    // iPhone Safari has no install prompt: the card says how.
    await expect(card).toContainText("tap Share, then Add to Home Screen");
    return;
  }
  await expect(card).toHaveCount(0);
  await page.evaluate(() => {
    const e = Object.assign(new Event("beforeinstallprompt", { cancelable: true }), {
      prompt: async () => void ((window as unknown as { prompted: boolean }).prompted = true),
      userChoice: Promise.resolve({ outcome: "accepted" }),
    });
    window.dispatchEvent(e);
  });
  await card.getByRole("button", { name: "Install" }).click();
  await expect(card).toHaveCount(0);
  expect(await page.evaluate(() => (window as unknown as { prompted: boolean }).prompted)).toBe(true);
});

// Which kinds of notifications the account gets is kept on the account, whatever the device.
test("Me turns notification kinds off and on", async ({ page, account: _, phone }) => {
  // Headless Chromium denies notifications whatever it's granted: as a browser that hasn't asked yet.
  await page.addInitScript(() => "Notification" in window && Object.defineProperty(Notification, "permission", { get: () => "default" }));
  await page.reload();
  await page.getByRole("link", { name: "Me" }).click();
  const kudos = page.getByRole("switch", { name: "Kudos on my workouts" });
  await expect(kudos).toBeChecked();
  await kudos.click();
  await expect(kudos).not.toBeChecked();
  await page.reload();
  await expect(kudos).not.toBeChecked();
  await expect(page.getByRole("switch", { name: "Comments on my workouts" })).toBeChecked();
  await kudos.click();
  await expect(kudos).toBeChecked();
  // An iPhone browser has push only once installed; desktop Chromium can turn it on here.
  if (phone) await expect(page.getByText(/install the app first|can't show notifications/)).toBeVisible();
  else {
    const device = page.getByRole("switch", { name: "On this device" });
    await expect(device).toBeEnabled();
    await expect(device).not.toBeChecked();
  }
});

// Put away mid-rest, the app asks the server to push "rest over" to this browser; back, or the rest skipped, it calls
// that off. (The push itself is the API journey's.)
test("a rest in the background rings through a push", async ({ page, account: _ }) => {
  // Its own: an endpoint belongs to one account, and tests run side by side.
  const endpoint = `https://fcm.googleapis.com/fcm/send/${crypto.randomUUID()}`;
  await page.addInitScript((endpoint) => {
    // This browser has notifications on (headless ones have no push service), and can be put in the background.
    const pushManager = { getSubscription: async () => ({ endpoint }) };
    const w = window as unknown as { PushManager: unknown; Notification: unknown };
    w.PushManager ??= function () {};
    w.Notification ??= { permission: "granted" };
    Object.defineProperty(ServiceWorkerRegistration.prototype, "pushManager", { get: () => pushManager });
    let hidden = false;
    Object.defineProperty(document, "visibilityState", { get: () => (hidden ? "hidden" : "visible") });
    (window as unknown as { hide: (h: boolean) => void }).hide = (h) => {
      hidden = h;
      document.dispatchEvent(new Event("visibilitychange"));
    };
  }, endpoint);
  await page.reload();
  await page.evaluate(() => navigator.serviceWorker.ready);
  const subscribed = await page.evaluate(
    (endpoint) =>
      fetch("/api/push/subscription", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: "e2e", endpoint, keys: { p256dh: "BHfIbkedHn47s1CV319c69Z74GWJ-uuIGSAxJVysVVsf2hv4TlAxw9YDqGaPmOHyOgf7GFxR0ZuagoyIKJgAmL0", auth: "AAECAwQFBgcICQoLDA0ODw" } }),
      }).then((r) => r.status),
    endpoint,
  );
  expect(subscribed).toBe(204);
  const hide = (h: boolean) => page.evaluate((h) => (window as unknown as { hide: (h: boolean) => void }).hide(h), h);
  const rest = (method: string) => page.waitForResponse((r) => r.url().endsWith("/api/push/rest") && r.request().method() === method);

  await page.getByRole("link", { name: "New routine" }).click();
  await page.getByLabel("Routine name").fill("Leg day");
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByLabel("Weight, set 1").fill("100");
  await page.getByLabel("Reps, set 1").fill("5");
  await page.getByRole("button", { name: "Save" }).click();
  await page.getByRole("button", { name: "Start routine" }).click();
  await page.getByRole("button", { name: "Set 1 done" }).click();
  await expect(page.getByRole("timer", { name: "Rest" })).toBeVisible();

  let scheduled = rest("PUT");
  await hide(true);
  const put = await scheduled;
  expect(put.status()).toBe(204);
  expect(put.request().postDataJSON()).toMatchObject({ endpoint });
  let cancelled = rest("DELETE");
  await hide(false);
  expect((await cancelled).status()).toBe(204);

  scheduled = rest("PUT");
  await hide(true);
  await scheduled;
  cancelled = rest("DELETE");
  await page.getByRole("button", { name: "Skip" }).click();
  expect((await cancelled).status()).toBe(204);
});
