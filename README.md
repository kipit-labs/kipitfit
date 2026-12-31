<p align="center"><img src="web/public/icon.svg" alt="" width="96"></p>

<h1 align="center">kipitfit</h1>

<p align="center">
  <b>Self-hosted workout tracker.</b><br>
  Plan routines, log every set at the gym, see your records and progress, and follow your friends' training.
</p>

<p align="center">
  <a href="https://kipit-labs.github.io/kipitfit/">Website</a> ·
  <a href="https://kipit-labs.github.io/kipitfit/demo/">Demo</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/design.md">Design</a>
</p>

One Go binary with SQLite and the React app embedded, installed on the phone as a PWA, in the spirit of Hevy.
Invite-only unless you open registration, English and French, kg and lb.

- **Workouts**: log every set against last time's, with a rest timer, supersets and set types. The live workout stays on
  the phone, so it works without signal.
- **Next weight**: each exercise of a routine says what to lift next and why, from your last sessions.
- **Routines** in folders, from over 850 exercises or your own.
- **Programs**: your routines in order over several weeks. The app says which is today's; miss a day and the plan waits.
- **Progress**: records spotted as you lift, charts per exercise, sets per muscle and body measurements.
- **Friends**: a feed with kudos and comments. Each workout is private, for friends or public. Block someone, and neither
  finds the other's.
- **Your data**: import from Hevy and Strong, export as CSV or JSON.
- **AI agents** read your training and plan routines over [MCP](#ai-agents), once you let them in.

[docs/design.md](docs/design.md) explains the choices and lists what is left for later.

## Screenshots

<table>
  <tr>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/routines-dark.png">
  <img alt="Routines grouped in a folder, each with when it was last done and a button to start it" src="docs/screenshots/routines-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/live-dark.png">
  <img alt="A live workout: sets ticked off against last time's, duration, volume and the rest timer" src="docs/screenshots/live-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/routine-dark.png">
  <img alt="Editing a routine: rest time, warm-up and working sets with target weights and rep ranges" src="docs/screenshots/routine-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/exercises-dark.png">
  <img alt="The exercise library, searchable and filtered by muscle, equipment and category" src="docs/screenshots/exercises-light.png">
</picture></td>
  </tr>
  <tr>
    <td align="center"><sub>Routines, in folders</sub></td>
    <td align="center"><sub>Log sets against last time, with a rest timer</sub></td>
    <td align="center"><sub>Plan sets, reps and rest</sub></td>
    <td align="center"><sub>Over 850 exercises, or your own</sub></td>
  </tr>
</table>

## Quick start

```sh
docker compose up --build
docker compose logs kipitfit | grep setup_token
```

Open http://localhost:8080, paste the setup token and create the admin account. Invite people from **Admin → Invites**:
each invite is a link that works once, for 7 days. Set `KIPITFIT_REGISTRATION_ENABLED=true` to let anyone sign up
too.

For development, run `make dev-api` and `make dev-web` side by side, then open http://localhost:5173 (Vite proxies
`/api`, `/mcp` and `/.well-known` to the Go server on :8080). The setup token is in the `make dev-api` output.

## AI agents

kipitfit is an [MCP](https://modelcontextprotocol.io) server at `<APP_URL>/mcp`: an AI agent can read your training, plan
routines and add body measurements, once you let it in by signing in. No token to copy.

```sh
claude mcp add --transport http kipitfit https://fit.example.com/mcp
```

Then run `/mcp` in Claude Code and pick kipitfit: your browser opens, you sign in if you aren't, and choose whether it
may read, write, or both. The account page lists the agents connected and disconnects them; one not used for 30 days, or a new
password, disconnects them too. An agent reaches only your own data, never your friends' workouts, and can't delete
anything. The agent must describe itself by a client ID metadata document, as Claude Code does.

| Tool | Needs | Does |
|---|---|---|
| `list_workouts` | read | Your workouts, newest first. |
| `get_workout` | read | A workout: every set, and the records it beat. |
| `search_exercises` | read | Exercises by name, muscle or equipment, with their ids. |
| `list_routines` | read | Your routines and folders. |
| `get_routine` | read | A routine: its exercises with their target sets, rest and notes. |
| `get_exercise_progress` | read | Your records on an exercise and every workout you did it in. |
| `list_measurements` | read | Your body measurements, newest first. |
| `create_routine` | write | Adds a routine. |
| `update_routine` | write | Changes a routine; the answer has it as it was too. |
| `add_measurement` | write | Adds a body measurement. |

## Configuration

Environment variables, all optional:

| Variable | Default | What |
|---|---|---|
| `KIPITFIT_ADDR` | `:8080` | Listen address for the app and API. |
| `KIPITFIT_DATA_DIR` | `/data` | Holds `kipitfit.db`. Local disk only, never NFS/SMB. |
| `KIPITFIT_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `KIPITFIT_APP_URL` | `http://localhost:<port>` | Public URL, used in invite links and link previews. Passkeys are bound to its host name: they are off at an IP address, and browsers need HTTPS (or localhost). |
| `KIPITFIT_COOKIE_SECURE` | `false` | `true` behind HTTPS: Secure session cookie and HSTS. |
| `KIPITFIT_REGISTRATION_ENABLED` | `false` | `true` lets anyone create an account once the admin exists; invites work either way. With email on, a sign-up confirms its address by a link first. |
| `KIPITFIT_SETUP_TOKEN` | random | Token required to create the first admin, instead of the one printed in the logs. |
| `KIPITFIT_SECRET_KEY` | none | Needed by admins: any long random string, sealing the authenticator apps' keys in the database. Admin pages need a second factor; without this key only a passkey can be one, and passkeys need `KIPITFIT_APP_URL` at a host name (HTTPS or localhost). With neither, kipitfit logs an error at start and no admin can open the admin pages. Keep it: changing it breaks the authenticator apps turned on. |
| `KIPITFIT_ADMIN_MFA` | `true` | `false` lets admins without a second factor use the admin pages; admins with one still pass it. Logged at start. Weaker: the password of an admin without one is then all an attacker needs. Signing in with kipitid, `KIPITID_ADMIN_MFA` there says whether an admin without one is an admin here at all, so the stricter of the two holds. |
| `KIPITFIT_AUDIT_RETENTION_DAYS` | `365` | How many days the audit log is kept. Older events are deleted for good, once a day, but each account's last sign-in. `0` keeps it for ever. |
| `KIPITFIT_REAL_IP_HEADER` | none | Header a reverse proxy puts the client IP in (`CF-Connecting-IP`, `X-Forwarded-For`). Needs `KIPITFIT_TRUSTED_PROXIES`. |
| `KIPITFIT_TRUSTED_PROXIES` | none | Comma-separated CIDRs or IPs allowed to set that header, e.g. the cluster's pod network. |
| `KIPITFIT_S3_ENDPOINT` | none | S3-compatible endpoint for exercise pictures, e.g. `http://rustfs:9000`. Without it, media is off: equipment icons. |
| `KIPITFIT_S3_BUCKET` | `kipitfit` | Bucket, created beforehand. Keep it private: the app streams from it. |
| `KIPITFIT_S3_ACCESS_KEY_ID`, `KIPITFIT_S3_SECRET_ACCESS_KEY` | none | Credentials with read and write on the bucket. |
| `KIPITFIT_S3_REGION` | `us-east-1` | RustFS and MinIO take any; R2 wants `auto`. |
| `KIPITFIT_SMTP_HOST` | none | The SMTP server email goes through (your provider's relay). Set, invites are emailed and "Forgot password?" mails a one-hour reset link, and a new email address takes effect once its link is opened; unset, no email at all. |
| `KIPITFIT_SMTP_PORT`, `KIPITFIT_SMTP_SECURITY` | `587`, `starttls` | `starttls` (587), `tls` (465) or `none` (a relay on the same network, never with a password). |
| `KIPITFIT_SMTP_USERNAME`, `KIPITFIT_SMTP_PASSWORD` | none | The sign-in, if the server wants one (PLAIN or LOGIN). |
| `KIPITFIT_SMTP_FROM` | none | The sender, e.g. `kipitfit <fit@example.com>`; required with a host. |
| `KIPITFIT_OIDC_ISSUER` | none | An OpenID Connect provider to sign in at, e.g. kipitid's `https://id.example.com`. The sign-in page then has a "Sign in with id.example.com" button. |
| `KIPITFIT_OIDC_CLIENT_ID`, `KIPITFIT_OIDC_CLIENT_SECRET` | none | kipitfit's client at the provider; required with an issuer. Register `<KIPITFIT_APP_URL>/api/auth/oidc/callback` as its redirect URI and `<KIPITFIT_APP_URL>/` as its post-logout one. |
| `KIPITFIT_LOCAL_LOGIN` | `true` | `false` hides the password form and refuses password and passkey sign-in, setup, invites and resets, and ends the sessions they made: the provider is the only way in. The sign-in page then goes straight to the provider, except just after signing out or leaving, or when a sign-in there failed. Linking an account made before still takes its password or a passkey, once. Needs an issuer. |

**Home page.** Signed out, `/` is a home page (`web/home.html`, `web/src/home/`) prerendered to static HTML at build
time, in English and French and with or without "Create an account" (`KIPITFIT_REGISTRATION_ENABLED`); signed in, it is
the app. The language is the `lang` cookie's, which the app writes too, else the browser's. `/robots.txt` and
`/sitemap.xml` use `KIPITFIT_APP_URL`. The service worker never keeps the home page: offline, the app opens. Its preview
picture, `web/public/og.png`, is a 1200×630 screenshot of the English page: take it again when the hero changes. The
[website](https://kipit-labs.github.io/kipitfit/) is the same page without the ways to sign in, published from `main`
(`web/scripts/pages.mjs`). Its [demo](https://kipit-labs.github.io/kipitfit/demo/) is this same server built for
WebAssembly (`make demo`), running in the visitor's tab on an in-memory database with made-up training
(`web/src/demo`): nothing leaves the browser, and a reload starts it over. `make e2e-demo` checks it.

**Accounts.** Sign-in, sign-up, invites, password resets, passkeys, authenticator apps with recovery codes, browsers
signed in, members, bans and the audit log are the shared accounts module of kipitid
(`github.com/kipit-labs/kipitid/accounts`, its routes `accountshttp`) and its pages (`@kipit-labs/accounts`), as in
every kipit app; kipitfit adds its own profile fields (unit, visibility, plates, notifications). Admin pages need a
second factor from the last 15 minutes: an authenticator app (needs `KIPITFIT_SECRET_KEY`) or a passkey;
`KIPITFIT_ADMIN_MFA=false` lets in the admins who have none. **Admin → People → Audit log** lists the sign-ins, failures
and admin actions of the last year, to filter; `KIPITFIT_AUDIT_RETENTION_DAYS` keeps them longer, or less. Over HTTPS
the cookies are `__Host-` ones (`__Host-kipitfit_session`).

**Signing in with kipitid.** The first sign-in makes the account and links it to the provider's issuer and subject
(the `identities` table). The `groups` claim makes the person admin (`admin` or `kipitfit:admin`) or not, for that
session only (`sessions.admin`), and admin pages need kipitid's word that a second factor passed (`amr` holding `mfa`)
in the last 15 minutes, else they answer `provider_mfa_required` or `reauth_required` and the page signs in at kipitid
again. This holds with any provider: whoever its `groups` claim puts in `admin` or `kipitfit:admin` is a kipitfit
admin, so with another IdP make sure only your admins can be in those groups. Signing out of kipitfit signs out of the
provider too. kipitid doesn't verify emails yet, so a first sign-in with the email of an account made here never
links the two by itself: it lands on "Link your existing account", which waits, in that browser only, for that
account's password or one of its passkeys. Either links the account to kipitid once, as the same account with its
workouts; from then on it signs in at kipitid only, and kipitid's groups can make it admin. kipitid gives and takes
only the admins it made: one of kipitfit's own stays admin whatever kipitid says, and the last of kipitfit's own admins
can't be taken out, deleted or leave (`last_admin`), since kipitid could take its admins away at any time; one of
kipitid's admins can go while any other admin is left. shortcut: the
waiting sign-in is kept in memory (the kipitid client module), so a restart forgets it, and fit stays one process
anyway. An account kipitid made has no password and signs in only there: its password and second factors are
kipitid's, and deleting it needs a fresh sign-in at kipitid (`reauth_required`). For whoever signs in at kipitid, an
admin here can only ban them, sign them out or remove them, from kipitfit alone: password links, recovery links and
the admin role are refused (`at_provider`), and the People page doesn't offer them.

**Friends and profiles from kipitid.** When the issuer is kipitid (its discovery names `kipitid_changes_endpoint`),
kipitfit keeps a copy of its world: it pulls kipitid's changes at start, every 5 minutes and when kipitid pokes
`POST /api/kipitid/poke` (public, it carries nothing: set it as the client's `poke` URL), and the sync is the only
writer of the friendships and blocks. Every person of the world is a user here, with no email until they sign in ("not on
kipitfit yet" in friends lists). Friend requests, accepts, removals and blocks go to kipitid (0.10.0 or later), and
answer `kipitid_failed` (503) when kipitid doesn't take them. The name, language and unit of an account
kipitid made are kipitid's: the account page shows the name and language and links to kipitid to change them, and the People page links to its admin,
and `PATCH /api/me` refuses them (`profile_at_provider`); plates, notifications and suggested weights stay here. People's pictures are kipitid's too: kipitfit shows them, fetched from kipitid for signed-in people only, and the
avatar drawn from their id to everyone else, or without kipitid. kipitfit can wear kipitid's theme (0.12.0 or later): "Use this
server's theme" on kipitfit, in Admin › Apps at kipitid, gives it the colours, corners, font and density set there, within
5 minutes and at the next page load; off, or alone, it has its own. The link opens
`<issuer>/account?from=<client ID>`, so kipitid's page links back to kipitfit. A ban or a sign-out everywhere at
kipitid ends the sessions here, and a sign-in kipitid made before it (one waiting to link, say) starts none
(`sign_in_revoked`); a session such a sign-in started anyway (dated by kipitid's sign-in) ends at its next use,
and a ban's never comes back once it is lifted. Signing out of one kipitid session (one browser, or another app) ends
only the sessions signed in from it (`sessions.sid`, the ID token's `sid`) and those that kept none, by the time they
were made here or signed in at kipitid; the sign-ins from the person's other kipitid sessions still start sessions. A deletion
there deletes the user here. On its first sync kipitfit pushes the friendships and blocks between accounts already
linked; linking an account later pushes its own (the person the sync had made for it gives way, their
friendships and blocks moving onto the account). A linked account's profile is kipitid's from then on. Linking at another provider leaves
the profile here. An account the provider made while it wasn't kipitid is settled the same way once it is. A link kipitid doesn't take holds but signs no one in
(`kipitid_failed`): the next sign-in at kipitid finishes it first.
Friend requests and accepts push to the browsers from the sync, wherever they were made (another app's too), unless
older than 15 minutes (a snapshot storing old ones again), or of an
account whose link kipitid is still taking (its friendships come back from their import, as if just made).
Deleting the account only leaves kipitfit: everything of
yours here goes, but you stay a person of the world with your friendships and blocks (the account is kipitid's to delete). If
kipitfit can't reach the issuer at start to tell whether it is kipitid (kipitid deployed alongside, its certificate
not ready yet), it waits for it, logging each wait, and doesn't start if it still can't after 2 minutes; nor does a
database kipitid's sync wrote, with no issuer or one that isn't kipitid, until it leaves kipitid.

**Who sees the workouts, connected to kipitid.** What the person set at kipitid, for every app, unless the account page here says
otherwise: "Same as kipitid", or a choice of kipitfit's own, which kipitid isn't told and never changes. An account
that is linked keeps showing its workouts as before: when kipitid's visibility isn't the same, the stricter of the two
holds, then and at each later change there, until the person picks one here or "Same as kipitid". A workout's own
visibility comes before all of these.

**Leaving kipitid.** One command takes kipitfit off kipitid and keeps everyone, with their workouts and friends. It asks
kipitid nothing, so it works once kipitid is gone.

1. Stop kipitfit and back up its data folder (`kipitfit.db`, and `kipitfit.db-wal` if there is one). One left running
   lets no one in from kipitid once the command is done, not even a sign-in under way.
2. With the `KIPITFIT_OIDC_*` settings still there, run it with the email of the person who will be admin. They must have
   signed in to kipitfit before:

   ```sh
   docker compose run --rm kipitfit leave-kipitid ana@example.com
   ```

3. Remove `KIPITFIT_OIDC_ISSUER`, `KIPITFIT_OIDC_CLIENT_ID`, `KIPITFIT_OIDC_CLIENT_SECRET` and `KIPITFIT_LOCAL_LOGIN` from
   the settings, and start kipitfit. Started with them, it connects to kipitid again: run the command again.
4. The admin opens the link the command printed, within 24 hours, and chooses a password. Run again, the command gives a
   new link. The admin pages need a second factor made here: see `KIPITFIT_SECRET_KEY`.
5. On **Admin → People**, everyone marked *Pending* has no way in yet: *Password link* makes theirs. Someone who had never
   signed in here types their email with it.

Friendships and blocks are kipitfit's own from then on; pictures go, being kipitid's. Everyone who signed in at kipitid is signed out and their AI agents disconnected; kipitid's other admins become members,
and its bans are kipitfit's, for an admin to lift. A command refused or interrupted changes nothing.

To come back, set the same issuer again and restart. Whoever has no password or passkey here signs in at kipitid as
before; the others are asked to link their account once. Profiles are kipitid's again, and so are friendships and blocks: those made
meanwhile go to kipitid, and one removed meanwhile comes back if kipitid still has it. A ban taken over when leaving
stays until an admin lifts it here too.

## Exercise pictures

kipitfit ships no exercise pictures: the good ones are licensed and can't be republished. Each deployment imports its
own **pack**, which uploads the pictures to your bucket and becomes the exercise library:

```sh
kipitfit pack import repdb-free                      # RepDB's free tier, downloaded from repdb.co
kipitfit pack import --sha256 <hex> repdb-free ./repdb-free.zip   # or a copy you keep
```

In a container, run it in the app's own: `docker compose exec kipitfit /kipitfit pack import repdb-free` (or
`kubectl exec deploy/kipitfit -- /kipitfit pack import repdb-free`). It prints the ZIP's SHA-256; running it again
skips the pictures already uploaded. Routines and workouts keep their history: each moves to the pack exercise with the
same name and kind, the old library is archived. Respect the pack's licence: RepDB's free tier asks for the credit
"Exercise data by RepDB (repdb.co)", which kipitfit shows on **Account → About**.

## Architecture

Clean architecture: dependencies point inward, `domain` has no framework imports. depguard in `.golangci.yml`
enforces the layers.

```
cmd/kipitfit/              composition root: wire(), the HTTP server, `kipitfit pack import`, `kipitfit leave-kipitid`
internal/
  domain/                  entities, repository and service ports, coded errors, shared rules
  usecase/                 the logic, one Service per area: users, exercises, library, routines, programs, workouts, records
  infrastructure/
    sqlite/                bun models, repositories, goose migrations (WAL, one connection, snapshot before upgrades)
    media/                 S3-compatible bucket for pack pictures (minio-go), and an in-memory one for tests
    exercisedb/            the built-in exercise library (free-exercise-db, embedded)
    pack/                  readers for vendor exercise packs (RepDB)
  delivery/mcp/            the tools AI agents call, over the use cases
  delivery/http/           handlers, the accounts module's routes (accountshttp), security headers
  config/                  KIPITFIT_* settings
web/                       React app (src/features/<area>, src/lib); web/embed.go embeds web/dist
                           Its friends, kudos and comments UI is the shared @kipit-labs/social package
```

Adding a feature usually means: an entity or port in `domain`, a service in `usecase`, an adapter in
`infrastructure`, and a handler in `delivery/http`, wired in `cmd/kipitfit/main.go`.

## API

JSON over HTTP with a session cookie (`kipitfit_session`, `__Host-kipitfit_session` over HTTPS). Mutations from another origin are refused.
Errors answer `{"error": "...", "code": "...", "params": {...}}`; the app shows `errors.<code>` from its catalogs.
`optional` routes answer signed-out callers too, as someone who sees only `public` workouts: a shared link opens
without an account. The page `/workouts/{id}` of a `public` workout carries Open Graph and Twitter tags (title,
summary, `card.png`, URLs from `KIPITFIT_APP_URL`), so chat apps show a preview.

| Method | Path | Auth | Does |
|---|---|---|---|
| GET | `/api/health` | none | 204 when up. |
| GET | `/api/auth/state` | none | The accounts module's state (`setupRequired`, `registrationOpen`, `emailEnabled`, `passkeys`, `localOff`, `user?`, `adminAccess?`, `mfa?`…) with `oidc?`, the provider's issuer URL, `account?`, its account page (`<issuer>/account?from=<client ID>`) when it is kipitid, and `theme?`, the look kipitid's admin has the app take. |
| | `/api/auth/…`, `/api/me/…`, `/api/invites/…`, `/api/admin/users…`, `/api/admin/invites…`, `/api/admin/groups`, `/api/admin/audit` | | The accounts module's routes (`accountshttp`, see its `routes.go`): setup, sign-in, sign-up and its email check, resets, recovery, second factors, passkeys, sessions, invites, members (an admin sees and ends a member's sessions, `/api/admin/users/{id}/sessions[/{sid}]`, and deletes an account, `DELETE /api/admin/users/{id}`, which for an account linked to kipitid means it leaves kipitfit), bans, the audit log. |
| POST | `/api/auth/logout` | none | Ends the session: `204`, or `200` `{redirect}` for a session signed in at the provider, where the page sends the browser to sign out there too. |
| GET | `/api/auth/oidc/start` | none | `?next=/page`: sends the browser to the provider to sign in; `&prompt=login` asks it to check who it is again. |
| GET | `/api/auth/oidc/callback` | the provider's code | Signs in or makes the account, then lands on `next`; the email of an account made here lands on `/link-account`; a failure lands on `/?external_error=<code>`. A refused or expired sign-in counts against the network (an IPv6 /64 as one) like a failed password sign-in (then `too_many_attempts`): each code fit redeems counts at the provider against fit's own address. |
| PATCH | `/api/me` | session | `{name?, language?, unit?, visibility?, plates?, pushMuted?, suggestOff?}` (`plates` `{barG, platesG}`: the bar and plate sizes you own, `plates_invalid` outside a 0–100 kg bar and 1–20 sizes; `null` on the user is the standard set of their unit): visibility (who sees your workouts) `private`, `friends` (the default) or `public`; language `""`, `en` or `fr`; unit `kg` or `lb`; `pushMuted` the notification kinds turned off (`rest`, `kudos`, `comment`, `friend`; `push_kind_invalid`); `suggestOff` stops the suggested weights. Connected to kipitid, a linked account edits its name, language and unit there: `403` `profile_at_provider`; its `visibility` is kipitfit's own choice, or `null` for the same as kipitid (`visibility_invalid` before a sync brought it). The user tells `kipitidVisibility`, missing until then, and `visibilityFrom`: `kipitid` followed, `link` kept when the account was linked, `app` picked here. |
| DELETE | `/api/me` | session | The module's (`{password}`, or a fresh sign-in at kipitid for an account it made: `reauth_required`): deletes your account and everything of yours (workouts, routines, exercises, measurements, friendships, kudos, comments, devices) and signs you out; connected to kipitid, you stay a person of its world, with your friendships, not on kipitfit anymore. `wrong_password` (counts against the IP like a failed sign-in); `last_admin` for the last of kipitfit's own admins, or the last admin at all (make someone else admin first), leaving included. |
| GET | `/api/exercises` | session | The library and your own exercises, by name, without instructions. Search and filters run in the app. |
| GET | `/api/exercises/{id}` | session | One exercise with its instructions. Another user's exercise is a 404. |
| POST | `/api/exercises` | session | `{name, kind, category?, equipment?, primaryMuscles, secondaryMuscles?}`: creates your own exercise. |
| PATCH | `/api/exercises/{id}` | session | Same fields, all optional. Library exercises answer 403 `library_exercise_readonly`. |
| DELETE | `/api/exercises/{id}` | session | Deletes your own exercise; one a routine or workout uses is archived instead: hidden from the list, still in routines, its GET says `archived: true`. |
| PUT | `/api/exercises/{id}/step` | session | `{stepG}`: how much a suggested weight moves by for this exercise, in grams (100 to 50 000: `step_invalid`); `null` for the usual one. |
| GET | `/api/exercises/{id}/progress` | session | `{records, repRecords, sessions}`: your current best of each record kind, the heaviest weight for 1–12 reps, and every workout with it, newest first (`sets`, `best` per record kind, the `records` it beat). Archived exercises too. |
| GET | `/api/routines` | session | `{folders, routines}` in order; each routine has its `exercises` (with the `exercise` itself, archived too), target `sets` and `lastDoneAt`. |
| POST | `/api/routines` | session | `{name, notes?, folderId?, exercises: [{exerciseId, superset?, restS?, notes?, sets: [{type, weightG?, repsMin?, repsMax?, durationS?, distanceM?}]}]}`: added after your others. At most 50 exercises and 50 sets each. |
| PUT | `/api/routines/{id}` | session | Same body: replaces the whole routine. Another user's routine is a 404. |
| DELETE | `/api/routines/{id}` | session | Deletes a routine. |
| PUT | `/api/routines/order` | session | `{folders?: [id], routines?: [id]}`: each listed folder or routine takes its index as position. |
| GET | `/api/folders` | session | Your folders, in order. |
| POST | `/api/folders` | session | `{name}`: added after your others. |
| PATCH | `/api/folders/{id}` | session | `{name}`: renames. |
| DELETE | `/api/folders/{id}` | session | Deletes a folder; its routines stay, in no folder. |
| GET | `/api/programs` | session | `[{id, name, weeks, days: [{day, routineId}], startedAt, last: {week, day, doneAt}}]`: `startedAt` set on the one followed, `last` the furthest day done since, `null` before the first. Weeks and days count from 0; `day` has holes where a routine was deleted. |
| POST | `/api/programs` | session | `{name, weeks, routines: [id]}`: a week's routines in order, 1 to 14 (`program_days_invalid`), for 1 to 52 weeks (`program_weeks_invalid`). |
| PUT | `/api/programs/{id}` | session | Same body: replaces the program. The one followed keeps its place. |
| DELETE | `/api/programs/{id}` | session | Deletes a program; its routines and your workouts stay. |
| PUT | `/api/programs/{id}/active` | session | Follows it from week 1; the one followed stops. |
| DELETE | `/api/programs/{id}/active` | session | Stops it; your workouts stay. |
| PUT | `/api/workouts/{id}` | session | `{title, notes?, visibility?, routineId?, program?, startedAt, endedAt, exercises: [{exerciseId, superset?, notes?, sets: [{type, weightG?, reps?, rpe?, durationS?, distanceM?}]}]}` under the ULID the phone made at start: creates the workout, or replaces it, so a retried finish saves once. Values follow the exercise kind; `rpe` 6–10 by 0.5. Returns it with `volumeG` (weight × reps of the non-warm-up sets; under bodyweight exercises your bodyweight of the day counts too, added or less the assistance, for you only) and the `records` it beat (`{exerciseId, kind, value, previous, exercise, set, …}`; `set` −1 for a workout total). `visibility` `""` (the default) follows your profile's. `program` `{id, week, day}` marks that day of a program done; it isn't returned, and one that no longer exists is ignored. Another user's id is a 404. |
| GET | `/api/workouts?after=` | session | `{workouts, next?}`: 20 workouts with their exercises, sets and `records`, newest first; pass `next` as `after` for the next page. |
| GET | `/api/workouts/{id}` | optional | One workout with its exercises, sets and `records`. Someone else's when its visibility (its own, else its owner's) lets you see it, with its `owner` `{id, name, picture?}`; else 404, as when either of you blocked the other. Signed out, only `public` ones. |
| GET | `/api/workouts/{id}/card.png` | optional | A `public` workout's 1200×630 link preview, in its owner's language and unit; else 404, as signed in with a block between you and its owner. Cached 5 minutes. |
| DELETE | `/api/workouts/{id}` | session | Deletes a workout; records are worked out from what's left. |
| POST | `/api/workouts/{id}/routine` | session | `{name?}`: a new routine of yours from a workout you may see (yours or a friend's), named after it unless `name`: its exercises, supersets and notes, each set a target (reps as min and max). Someone else's custom exercise becomes yours of the same name, made the first time. `201` with the routine. |
| PUT DELETE | `/api/workouts/{id}/kudos` | session | Gives or takes back your kudos on a workout you may see (yours too); 204 either way. Workouts carry `kudos`, `comments` (counts) and `kudoed`, without those of someone who has a block with you or the owner. |
| GET POST | `/api/workouts/{id}/comments` | optional (`GET`) | The comments on a workout you may see, oldest first, but those of someone who has a block with you or its owner: `{id, author: {id, name, picture?}, body, createdAt}`; `POST {body}` adds one (1–1000 characters; `comment_empty`, `comment_too_long`, `invalid_body`). |
| DELETE | `/api/workouts/{id}/comments/{commentId}` | session | Its author or the workout's owner deletes a comment; anyone else gets 404. |
| GET | `/api/feed?after=` | session | Like `/api/workouts`: your friends' workouts they share with friends or everyone, newest first, each with its `owner` and the `records` it beat in its owner's history. Never yours. |
| GET | `/api/social/connections` | session | `{friends, incoming, outgoing}`: people (`{id, name, joined, picture?}`, never an email; `joined` false for someone of kipitid not on kipitfit yet), newest first. Not the requests of people you blocked. |
| PUT | `/api/social/friends/{id}` | session | Sends a friend request, or accepts theirs: `{relation}`, `outgoing` or `friends`. `self_friend` for yourself, `unblock_first` for someone you blocked. To someone who blocked you it stays pending: they never see it. |
| DELETE | `/api/social/friends/{id}` | session | Unfriends, cancels a request or declines one; 404 when there is none. |
| GET | `/api/social/people/{id}` | optional | `{user, visibility, relation, canView}`: a user as you see them; `relation` `none`, `self`, `friends`, `outgoing`, `incoming`, or `blocked` for someone you blocked. Someone who blocked you looks private and not your friend. Signed out, 404 unless their workouts are `public`. |
| GET | `/api/social/people/{id}/picture?v=` | session | Their picture at kipitid, a JPEG; `v` is their `picture`, new with each one. 404 for any other, and without kipitid. |
| GET | `/api/social/blocks` | session | The people you blocked, newest first. |
| PUT | `/api/social/blocks/{id}` | session | Blocks them: a friendship or request between you ends, and they aren't told. 204; `self_block` for yourself. |
| DELETE | `/api/social/blocks/{id}` | session | Unblocks them, 404 when you didn't block them. The friendship doesn't come back. |
| GET | `/api/users/{id}/workouts?after=` | optional | Like `/api/workouts`, the user's workouts you may see: all yours, a friend's `friends` and `public` ones, anyone else's `public` ones. |
| GET | `/api/measurements` | session | Your body measurements, oldest first: `{id, kind, value, measuredAt}`. `kind` `weight` (grams), `body_fat` (tenths of a percent), or a length in millimetres: `neck`, `chest`, `waist`, `hips`, `arm_l`, `arm_r`, `thigh_l`, `thigh_r`, `calf_l`, `calf_r`. |
| POST | `/api/measurements` | session | `{kind, value, measuredAt}`: adds one (`measurement_kind_invalid`, `measurement_value_invalid` above 1 t, 100 % or 3 m, `measurement_date_invalid` more than a day ahead). |
| DELETE | `/api/measurements/{id}` | session | Deletes one of yours; anyone else's is 404. |
| POST | `/api/import/preview` | session | Multipart `file` (a Hevy or Strong CSV, ≤ 10 MB, else `file_too_large`), `unit` (`kg`/`lb`: Strong's unlabelled weights), `tz` (IANA, the phone's): `{source, workouts, new, exercises: [{name, sets, exercise, kind}]}`, `exercise` `null` for a new custom one of `kind`. `import_format`, `import_empty`. |
| POST | `/api/import` | session | The same form plus `mapping` (JSON `{name: exerciseId or ""}` for a new exercise, the names whose match you changed): imports the workouts not in your history yet (same start minute), private. `{imported, skipped, exercises}` (created); the picks are kept for the next import. |
| GET | `/api/export.csv?tz=` | session | Your workouts as a Hevy CSV download (`weight_kg`, `distance_km`), local times in `tz` (IANA, UTC when none): what Hevy, Strong and `/api/import` read. |
| GET | `/api/export.json` | session | Everything kipitfit keeps of you as a JSON download: `{exportedAt, account, exercises (your own), exerciseSteps, routines, programs, workouts, measurements}`; no password or sessions. |
| GET | `/api/push` | session | `{publicKey, devices: [{name, endpoint, createdAt}]}`: the VAPID key browsers subscribe with, and your browsers that get notifications. |
| PUT | `/api/push/subscription` | session | `{name, endpoint, keys: {p256dh, auth}}` (the browser's `PushSubscription.toJSON()` and a device name): this browser gets your notifications (kudos, comments, friend requests), in your language. Only known push services (`push_endpoint_invalid`). |
| DELETE | `/api/push/subscription` | session | `{endpoint}`: that browser of yours stops getting them. A browser its push service says is gone is dropped too. |
| PUT | `/api/push/rest` | session | `{endsAt, endpoint}`: pushes "rest over" to that browser of yours at `endsAt` (within the hour: `rest_end_invalid`), replacing your last one. The app asks when it goes to the background mid-rest. Kept in memory: a restart drops it. |
| DELETE | `/api/push/rest` | session | Calls your rest push off; 204 when there was none. |
| GET | `/api/previous?exercise=a,b,c` | session | `{exerciseId: [sets]}`: each exercise's sets in your latest workout that has it, one list per time it appears there, in order (at most 50 exercises). |
| GET | `/api/recent` | session | `{exerciseId: {stepG, sessions: [{routineId, times: [sets]}]}}`: for each exercise in your routines, or with a step of yours, its last 6 workouts, newest first, one list of sets per time it appears there. The next weight is worked out from it. |
| GET | `/api/bests?exercise=a,b,c` | session | `{exerciseId: {kind: value}}`: your current bests, for spotting records while logging (at most 50 exercises; never-done ones left out). |
| GET | `/api/stats?from=<RFC 3339>` | session | each workout since `from` (≤ 400 days back), oldest first: `{id, startedAt, endedAt, volumeG, sets, muscles: {muscle: working sets}}` |
| GET | `/api/library` | session | `{pack, media}`: the imported pack (`name`, `version`, `credit`, `creditUrl`), `null` for the built-in library; whether a media bucket is set. |
| GET | `/api/media/{key}` | session | A pack picture from the bucket (`media` keys of an exercise), cached for a year. |

Passwords: 10 characters minimum, 72 bytes maximum (bcrypt).

## Development

`make test`, `make lint`, `make build` (binary in `bin/`), `make docker`. `make cover` runs every Go test with the race
detector and fails under `COVERAGE_FLOOR`; CI runs it. The end-to-end journeys in `cmd/kipitfit/*_test.go` drive the
real wiring over HTTP on a fresh SQLite database (media in memory), and `routes_test.go` lists who may call each route. `make e2e` builds the app and runs the UI tests (`web/e2e`) with
Playwright in its Docker image: WebKit at iPhone size and desktop Chromium, on the real binary and a fresh database. Rules for contributors (and coding agents) are in
[AGENTS.md](AGENTS.md).

## License

MIT. The built-in exercise library comes from [free-exercise-db](https://github.com/yuhonas/free-exercise-db) by
yuhonas (Unlicense); see [internal/infrastructure/exercisedb/NOTICE.md](internal/infrastructure/exercisedb/NOTICE.md). Imported packs keep their own
licences.
