// kipitfit's service worker: the app opens with no signal, as at the gym.
// - Pages: the network first, else the last index.html. "/" is the home page for the signed out, never kept: it isn't
//   the app, and would open in its place with no signal.
// - /assets (hashed names): from the cache, else the network, kept.
// - GET /api: the network first (up to a few seconds), else its last answer. Cleared when someone signs in or out or deletes their account,
//   so one account never sees another's data. Media and exports are left to the network.
// - Push: shows what the server sends (kudos, comments, friends, the end of a rest); a tap opens its page.
// Mutations go to the network: the live workout's outbox retries them.

// Not "shell", the name before the home page: a worker from then keeps whatever "/" answers in it.
const SHELL = "app";
const ASSETS = "assets";
const API = "api";
const API_WAIT_MS = 4000;

const isApp = (html) => html.includes('id="root"');
const assetsOf = (html) => [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((m) => m[1]);

const keepShell = async (html) =>
  (await caches.open(SHELL)).put("/", new Response(html, { headers: { "Content-Type": "text/html; charset=utf-8" } }));

self.addEventListener("install", (e) => {
  e.waitUntil(
    (async () => {
      // Not "/": this is the app whoever is signed in.
      const res = await fetch("/login", { cache: "no-cache" });
      const html = await res.text();
      if (!res.ok || !isApp(html)) throw new Error("no app to keep"); // the browser tries again at the next visit
      await keepShell(html);
      await (await caches.open(ASSETS)).addAll(assetsOf(html));
    })().then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (e) => e.waitUntil(Promise.all([self.clients.claim(), caches.delete("shell")])));

self.addEventListener("fetch", (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;
  if (req.method !== "GET") {
    const signsInOrOut = /^\/api\/(auth\/(login|logout|setup|register)|invites\/accept)$/.test(url.pathname);
    if (signsInOrOut || (req.method === "DELETE" && url.pathname === "/api/me")) e.waitUntil(caches.delete(API));
    return;
  }
  if (req.mode === "navigate") e.respondWith(page(req));
  else if (url.pathname.startsWith("/assets/")) e.respondWith(asset(req));
  else if (url.pathname.startsWith("/api/") && !/^\/api\/(media|export)/.test(url.pathname)) e.respondWith(api(req));
});

async function page(req) {
  try {
    const res = await fetch(req);
    if (res.ok && res.headers.get("Content-Type")?.startsWith("text/html")) {
      const html = await res.clone().text();
      if (isApp(html)) {
        await keepShell(html);
        prune(assetsOf(html));
      }
    }
    return res;
  } catch (err) {
    const cached = await caches.match("/", { cacheName: SHELL });
    if (cached) return cached;
    throw err;
  }
}

// A new release's index.html no longer names the last one's scripts and styles: they go (fonts stay).
async function prune(keep) {
  const cache = await caches.open(ASSETS);
  for (const req of await cache.keys()) {
    const path = new URL(req.url).pathname;
    if (/\.(js|css)$/.test(path) && !keep.includes(path)) await cache.delete(req);
  }
}

async function asset(req) {
  const cache = await caches.open(ASSETS);
  const cached = await cache.match(req);
  if (cached) return cached;
  const res = await fetch(req);
  if (res.ok) await cache.put(req, res.clone());
  return res;
}

// No signal and nothing kept: an API error the app shows in its language, rather than a bare network failure.
const offline = () =>
  new Response(JSON.stringify({ code: "offline", error: "no connection" }), { status: 503, headers: { "Content-Type": "application/json" } });

// Bad signal is often slow, not gone: past API_WAIT_MS the last answer is shown, and the network one still lands in
// the cache for next time.
async function api(req) {
  const cache = await caches.open(API);
  const network = fetch(req).then(async (res) => {
    if (res.ok) await cache.put(req, res.clone());
    return res;
  });
  const cached = await cache.match(req);
  if (!cached) return network.catch(offline);
  const late = new Promise((resolve) => setTimeout(() => resolve(cached), API_WAIT_MS));
  return Promise.race([network.catch(() => cached), late]);
}

self.addEventListener("push", (e) => {
  let m = {};
  try {
    m = e.data?.json() ?? {};
  } catch {}
  e.waitUntil(
    self.registration.showNotification(m.title || "kipitfit", {
      body: m.body,
      icon: "/icon-192.png",
      badge: "/icon-192.png",
      tag: m.tag,
      renotify: !!m.tag, // a second kudos on one workout replaces the first, and still rings
      data: { url: m.url || "/" },
    }),
  );
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const url = new URL(e.notification.data?.url || "/", self.location.origin);
  e.waitUntil(
    (async () => {
      const wins = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
      const win = wins.find((w) => new URL(w.url).origin === url.origin);
      if (!win) return self.clients.openWindow(url.href);
      await win.focus();
      await win.navigate(url.href).catch(() => {});
    })(),
  );
});
