// A fake OpenID Connect provider for the UI tests, standing in for kipitid: the code flow with PKCE, RS256 ID tokens,
// a sign-in form (email, name, admin of kipitfit, signed in an hour ago), a session cookie of its own, prompt=login,
// and sign-out. kipitid's own suite
// runs the client module against the real kipitid; this one tests kipitfit's side in a browser.
// With "kipitid" last, it also serves kipitid's sync to the app (/api/v1, as clienttest.NewKipitid): the people who
// signed in here and their friendships and blocks, an event per change, a poke to the app after each, and POST /e2e/befriend
// for a test to make someone of the world, not on the app, ask one of its people. POST /e2e/picture gives one a picture,
// POST /e2e/visibility sets who one says sees their posts.
// It also stands in for an AI agent connecting to the app (agents.e2e.ts).
// Usage: node e2e/oidc.mjs <port> <app URL> [kipitid]
import { createHash, createSign, generateKeyPairSync, randomBytes } from "node:crypto";
import { createServer } from "node:http";

const port = Number(process.argv[2]);
const app = process.argv[3];
const issuer = `http://localhost:${port}`;
const client = { id: "kipitfit", secret: "e2e-oidc-secret-0123456789abcdef" };
const callback = `${app}/api/auth/oidc/callback`;
const kipitid = process.argv[4] === "kipitid";

const { privateKey, publicKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
const jwk = { ...publicKey.export({ format: "jwk" }), kid: "e2e", alg: "RS256", use: "sig" };
const b64 = (v) => Buffer.from(typeof v === "string" ? v : JSON.stringify(v)).toString("base64url");
const random = () => randomBytes(24).toString("base64url");

const sessions = new Map(); // session cookie → person signed in here
const codes = new Map(); // code → { person, challenge, nonce }

function sign(claims) {
  const data = `${b64({ alg: "RS256", typ: "JWT", kid: "e2e" })}.${b64(claims)}`;
  return `${data}.${createSign("RSA-SHA256").update(data).sign(privateKey).toString("base64url")}`;
}

function cookie(req) {
  return /(?:^|;\s*)e2e_idp=([^;]+)/.exec(req.headers.cookie ?? "")?.[1];
}

function send(res, status, type, body, headers = {}) {
  res.writeHead(status, { "Content-Type": type, ...headers });
  res.end(body);
}

const escape = (s) => String(s).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);

/** Sends the browser back to the app with a code for person. */
function grant(res, q, person, headers = {}) {
  const code = random();
  codes.set(code, { person, challenge: q.get("code_challenge"), nonce: q.get("nonce") });
  const back = new URL(callback);
  back.search = new URLSearchParams({ code, state: q.get("state"), iss: issuer }).toString();
  send(res, 302, "text/plain", "", { Location: back.toString(), ...headers });
}

async function raw(req) {
  let raw = "";
  for await (const chunk of req) raw += chunk;
  return raw;
}

const body = async (req) => new URLSearchParams(await raw(req));

async function handle(req, res) {
  const url = new URL(req.url, issuer);
  if (url.pathname === "/.well-known/openid-configuration") {
    return send(res, 200, "application/json", JSON.stringify({
      issuer,
      authorization_endpoint: `${issuer}/authorize`,
      token_endpoint: `${issuer}/token`,
      jwks_uri: `${issuer}/keys`,
      end_session_endpoint: `${issuer}/end_session`,
      response_types_supported: ["code"],
      subject_types_supported: ["public"],
      id_token_signing_alg_values_supported: ["RS256"],
      code_challenge_methods_supported: ["S256"],
      authorization_response_iss_parameter_supported: true,
      ...(kipitid && { kipitid_changes_endpoint: `${issuer}/api/v1/changes` }),
    }));
  }
  if (url.pathname === "/keys") return send(res, 200, "application/json", JSON.stringify({ keys: [jwk] }));
  if (url.pathname === "/authorize") {
    const q = req.method === "POST" ? await body(req) : url.searchParams;
    if (q.get("client_id") !== client.id || q.get("redirect_uri") !== callback || q.get("response_type") !== "code" ||
        q.get("code_challenge_method") !== "S256" || !q.get("code_challenge") || !q.get("state")) {
      return send(res, 400, "text/plain", "bad authorization request");
    }
    if (req.method === "POST") {
      const email = q.get("email").trim().toLowerCase();
      const authTime = Math.floor(Date.now() / 1000) - (q.get("earlier") ? 3600 : 0);
      const admin = !!q.get("admin");
      // As kipitid, whose admins sign in with a second factor: the app's admin pages ask for it (amr "mfa").
      const person = { sub: `sub-${email}`, email, name: q.get("name"), groups: admin ? ["kipitfit:admin"] : [], amr: admin ? ["pwd", "mfa"] : ["pwd"], auth_time: authTime };
      const sid = random();
      sessions.set(sid, person);
      if (kipitid) upsertUser(person.sub, person.name ?? "");
      return grant(res, q, person, { "Set-Cookie": `e2e_idp=${sid}; Path=/; HttpOnly; SameSite=Lax` });
    }
    const person = sessions.get(cookie(req));
    if (person && q.get("prompt") !== "login") return grant(res, q, person);
    const hidden = [...q].map(([k, v]) => `<input type="hidden" name="${escape(k)}" value="${escape(v)}">`).join("");
    return send(res, 200, "text/html; charset=utf-8", `<!doctype html><html lang="en"><title>Fake kipitid</title>
<h1>Sign in to fake kipitid</h1><form method="post" action="/authorize">${hidden}
<label>Email <input name="email" type="email" required></label>
<label>Name <input name="name"></label>
<label><input name="admin" type="checkbox"> Admin of kipitfit</label>
<label><input name="earlier" type="checkbox"> Signed in an hour ago</label>
<button>Sign in</button></form>`);
  }
  if (url.pathname === "/token" && req.method === "POST") {
    const form = await body(req);
    const auth = Buffer.from((req.headers.authorization ?? "").replace(/^Basic /, ""), "base64").toString();
    const [id, secret] = auth ? auth.split(":").map(decodeURIComponent) : [form.get("client_id"), form.get("client_secret")];
    if (id !== client.id || secret !== client.secret) return send(res, 401, "application/json", '{"error":"invalid_client"}');
    const g = codes.get(form.get("code"));
    codes.delete(form.get("code"));
    const challenge = createHash("sha256").update(form.get("code_verifier") ?? "").digest("base64url");
    if (!g || form.get("redirect_uri") !== callback || challenge !== g.challenge) {
      return send(res, 400, "application/json", '{"error":"invalid_grant"}');
    }
    const now = Math.floor(Date.now() / 1000);
    const idToken = sign({ iss: issuer, aud: client.id, iat: now, exp: now + 600, nonce: g.nonce, email_verified: false, ...g.person });
    return send(res, 200, "application/json", JSON.stringify({ access_token: random(), token_type: "Bearer", expires_in: 600, id_token: idToken }));
  }
  if (kipitid && url.pathname.startsWith("/api/v1/")) return sync(req, res, url);
  if (kipitid && url.pathname === "/e2e/befriend" && req.method === "POST") {
    const b = JSON.parse(await raw(req));
    const from = `sub-${random()}`;
    upsertUser(from, b.name);
    befriend(from, `sub-${b.to}`);
    return send(res, 204, "text/plain", "");
  }
  if (kipitid && url.pathname === "/e2e/picture" && req.method === "POST") {
    const subject = `sub-${JSON.parse(await raw(req)).email}`;
    people.set(subject, { ...people.get(subject), picture: random() });
    event("user.upserted", subject);
    return send(res, 204, "text/plain", "");
  }
  if (kipitid && url.pathname === "/e2e/visibility" && req.method === "POST") {
    const { email, visibility } = JSON.parse(await raw(req));
    people.set(`sub-${email}`, { ...people.get(`sub-${email}`), visibility });
    event("user.upserted", `sub-${email}`);
    return send(res, 204, "text/plain", "");
  }
  if (kipitid && url.pathname === "/e2e/ban" && req.method === "POST") {
    const subject = `sub-${JSON.parse(await raw(req)).email}`;
    people.set(subject, { ...people.get(subject), banned: true });
    event("user.banned", subject);
    return send(res, 204, "text/plain", "");
  }
  if (url.pathname === "/end_session") {
    // As kipitid: only an ID token of the app signs the browser out.
    const hint = url.searchParams.get("id_token_hint") ?? "";
    const claims = hint.split(".").length === 3 ? JSON.parse(Buffer.from(hint.split(".")[1], "base64url").toString()) : {};
    if (claims.iss === issuer && claims.aud === client.id) sessions.delete(cookie(req));
    return send(res, 302, "text/plain", "", { Location: url.searchParams.get("post_logout_redirect_uri") ?? app });
  }
  // Not a provider's: an AI agent's own two pages, the document describing it and where the app sends its code.
  if (url.pathname === "/agent.json") {
    return send(res, 200, "application/json", JSON.stringify({
      client_id: `${issuer}/agent.json`,
      client_name: "Test agent",
      redirect_uris: [`${issuer}/agent`],
    }));
  }
  if (url.pathname === "/agent") return send(res, 200, "text/html; charset=utf-8", "<!doctype html><html lang=en><title>Agent</title><h1>Back at the agent</h1>");
  send(res, 404, "text/plain", "not found");
}

// Everyone's picture: a pink square.
const jpeg = Buffer.from("/9j/2wCEABsSFBcUERsXFhceHBsgKEIrKCUlKFE6PTBCYFVlZF9VXVtqeJmBanGQc1tdhbWGkJ6jq62rZ4C8ybqmx5moq6QBHB4eKCMoTisrTqRuXW6kpKSkpKSkpKSkpKSkpKSkpKSkpKSkpKSkpKSkpKSkpKSkpKSkpKSkpKSkpKSkpKSkpP/AABEIABAAEAMBIgACEQEDEQH/xAGiAAABBQEBAQEBAQAAAAAAAAAAAQIDBAUGBwgJCgsQAAIBAwMCBAMFBQQEAAABfQECAwAEEQUSITFBBhNRYQcicRQygZGhCCNCscEVUtHwJDNicoIJChYXGBkaJSYnKCkqNDU2Nzg5OkNERUZHSElKU1RVVldYWVpjZGVmZ2hpanN0dXZ3eHl6g4SFhoeIiYqSk5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFxsfIycrS09TV1tfY2drh4uPk5ebn6Onq8fLz9PX29/j5+gEAAwEBAQEBAQEBAQAAAAAAAAECAwQFBgcICQoLEQACAQIEBAMEBwUEBAABAncAAQIDEQQFITEGEkFRB2FxEyIygQgUQpGhscEJIzNS8BVictEKFiQ04SXxFxgZGiYnKCkqNTY3ODk6Q0RFRkdISUpTVFVWV1hZWmNkZWZnaGlqc3R1dnd4eXqCg4SFhoeIiYqSk5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFxsfIycrS09TV1tfY2dri4+Tl5ufo6ery8/T19vf4+fr/2gAMAwEAAhEDEQA/AI6KKKZ6p//Z", "base64");

// kipitid's world: people by subject, friendships by pair, blocks by who blocked then whom, and the event log the app pulls.
const epoch = random();
const people = new Map();
const friendships = new Map();
const blocks = new Map();
const events = [];
const pair = (a, b) => (a < b ? `${a} ${b}` : `${b} ${a}`);

function event(kind, subject, other) {
  events.push({ seq: events.length + 1, at: new Date().toISOString(), kind, subject, other });
  // As kipitid: an empty POST, answered at once; the app pulls.
  fetch(`${app}/api/kipitid/poke`, { method: "POST" }).catch(() => {});
}

function upsertUser(subject, name) {
  const had = people.get(subject);
  if (had && had.name === name) return;
  people.set(subject, { ...(had ?? { language: "", unit: "kg", visibility: "friends", banned: false }), subject, name });
  event("user.upserted", subject);
}

/** from asks to, or accepts to's request; the relation from from's side. */
function befriend(from, to) {
  const f = friendships.get(pair(from, to));
  if (f?.accepted) return "friends";
  if (f?.requester === from) return "outgoing";
  const now = new Date().toISOString();
  const row = f ? { ...f, accepted: true, acceptedAt: now } : { requester: from, addressee: to, accepted: false, createdAt: now };
  friendships.set(pair(from, to), row);
  event("friendship.upserted", row.requester, row.addressee);
  return row.accepted ? "friends" : "outgoing";
}

async function sync(req, res, url) {
  const json = (status, v) => send(res, status, "application/json", v === undefined ? "" : JSON.stringify(v));
  const auth = Buffer.from((req.headers.authorization ?? "").replace(/^Basic /, ""), "base64").toString();
  if (auth !== `${client.id}:${client.secret}`) return json(401, { error: "unauthorized", code: "unauthorized" });
  const path = `${req.method} ${url.pathname.slice("/api/v1".length)}`;
  const last = events.length;
  if (path === "GET /snapshot") {
    return json(200, { epoch, cursor: last, users: [...people.values()], friendships: [...friendships.values()], blocks: [...blocks.values()], deleted: [] });
  }
  if (path === "GET /changes") {
    const after = Number(url.searchParams.get("after"));
    const page = events.filter((e) => e.seq > after).map((e) => ({
      ...e,
      ...(e.kind.startsWith("user.") && { user: people.get(e.subject) }),
      ...(e.kind.startsWith("friendship.") && { friendship: friendships.get(pair(e.subject, e.other)) }),
      ...(e.kind.startsWith("block.") && { block: blocks.get(`${e.subject} ${e.other}`) }),
    }));
    return json(200, { epoch, cursor: Math.max(after, last), more: false, events: page });
  }
  const [, who, version] = /^GET \/users\/([^/]+)\/picture\/([^/]+)$/.exec(path) ?? [];
  if (who) {
    if (people.get(decodeURIComponent(who))?.picture !== version) return json(404, { error: "no picture", code: "no_picture" });
    return send(res, 200, "image/jpeg", jpeg);
  }
  let b = {};
  try {
    b = JSON.parse((await raw(req)) || "{}");
  } catch {
    return json(400, { error: "invalid body", code: "invalid_body" });
  }
  if (path === "POST /friendships" || path === "DELETE /friendships") {
    if (!people.has(b.from) || !people.has(b.to)) return json(404, { error: "unknown user", code: "unknown_user" });
    if (b.from === b.to) return json(400, { error: "self", code: "self_friend" });
    if (req.method === "POST") return json(200, { relation: befriend(b.from, b.to) });
    if (!friendships.delete(pair(b.from, b.to))) return json(404, { error: "no friendship", code: "not_found" });
    event("friendship.deleted", b.from, b.to);
    return send(res, 204, "text/plain", "");
  }
  if (path === "PUT /blocks") {
    if (friendships.delete(pair(b.from, b.to))) event("friendship.deleted", b.from, b.to);
    blocks.set(`${b.from} ${b.to}`, { blocker: b.from, blocked: b.to, createdAt: new Date().toISOString() });
    event("block.upserted", b.from, b.to);
    return send(res, 204, "text/plain", "");
  }
  if (path === "DELETE /blocks") {
    if (!blocks.delete(`${b.from} ${b.to}`)) return json(404, { error: "no block", code: "not_found" });
    event("block.deleted", b.from, b.to);
    return send(res, 204, "text/plain", "");
  }
  // The app's import: its people here sign in at kipitid first, so it has nothing to merge.
  if (path === "POST /import/friendships") return json(200, { merged: 0 });
  return json(404, { error: "not found", code: "not_found" });
}

createServer((req, res) => {
  handle(req, res).catch((e) => send(res, 500, "text/plain", String(e)));
}).listen(port);
