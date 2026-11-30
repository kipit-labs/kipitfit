<p align="center"><img src="web/public/icon.svg" alt="" width="96"></p>

<h1 align="center">kipitfit</h1>

<p align="center">
  <b>Self-hosted workout tracker.</b><br>
  Plan routines, log every set at the gym, see your records and progress, and follow your friends' training.
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/design.md">Design</a>
</p>

One Go binary with SQLite and the React app embedded, installed on the phone as a PWA, in the spirit of Hevy.
Invite-only unless you open registration, English and French, kg and lb.

**Status: skeleton.** Accounts work (first admin, sign-in, invites, profile). Exercises, routines, workouts,
records, friends and import come next; see [docs/design.md](docs/design.md) for the plan.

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
`/api` to the Go server on :8080). The setup token is in the `make dev-api` output.

## Configuration

Environment variables, all optional:

| Variable | Default | What |
|---|---|---|
| `KIPITFIT_ADDR` | `:8080` | Listen address for the app and API. |
| `KIPITFIT_DATA_DIR` | `/data` | Holds `kipitfit.db`. Local disk only, never NFS/SMB. |
| `KIPITFIT_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `KIPITFIT_APP_URL` | `http://localhost:<port>` | Public URL, used in invite links and link previews. Passkeys are bound to its host name: they are off at an IP address, and browsers need HTTPS (or localhost). |
| `KIPITFIT_COOKIE_SECURE` | `false` | `true` behind HTTPS: Secure session cookie and HSTS. |
| `KIPITFIT_REGISTRATION_ENABLED` | `false` | `true` lets anyone create an account once the admin exists; invites work either way. No email check yet (no mail). |
| `KIPITFIT_SETUP_TOKEN` | random | Token required to create the first admin, instead of the one printed in the logs. |
| `KIPITFIT_REAL_IP_HEADER` | none | Header a reverse proxy puts the client IP in (`CF-Connecting-IP`, `X-Forwarded-For`). Needs `KIPITFIT_TRUSTED_PROXIES`. |
| `KIPITFIT_TRUSTED_PROXIES` | none | Comma-separated CIDRs or IPs allowed to set that header, e.g. the cluster's pod network. |
| `KIPITFIT_S3_ENDPOINT` | none | S3-compatible endpoint for exercise pictures, e.g. `http://rustfs:9000`. Without it, media is off: equipment icons. |
| `KIPITFIT_S3_BUCKET` | `kipitfit` | Bucket, created beforehand. Keep it private: the app streams from it. |
| `KIPITFIT_S3_ACCESS_KEY_ID`, `KIPITFIT_S3_SECRET_ACCESS_KEY` | none | Credentials with read and write on the bucket. |
| `KIPITFIT_S3_REGION` | `us-east-1` | RustFS and MinIO take any; R2 wants `auto`. |
| `KIPITFIT_SMTP_HOST` | none | The SMTP server email goes through (your provider's relay). Set, invites are emailed and "Forgot password?" mails a one-hour reset link; unset, no email at all. |
| `KIPITFIT_SMTP_PORT`, `KIPITFIT_SMTP_SECURITY` | `587`, `starttls` | `starttls` (587), `tls` (465) or `none` (a relay on the same network, never with a password). |
| `KIPITFIT_SMTP_USERNAME`, `KIPITFIT_SMTP_PASSWORD` | none | The sign-in, if the server wants one (PLAIN or LOGIN). |
| `KIPITFIT_SMTP_FROM` | none | The sender, e.g. `kipitfit <fit@example.com>`; required with a host. |
| `KIPITFIT_OIDC_ISSUER` | none | An OpenID Connect provider to sign in at, e.g. kipitid's `https://id.example.com`. The sign-in page then has a "Sign in with id.example.com" button. |
| `KIPITFIT_OIDC_CLIENT_ID`, `KIPITFIT_OIDC_CLIENT_SECRET` | none | kipitfit's client at the provider; required with an issuer. Register `<KIPITFIT_APP_URL>/api/auth/oidc/callback` as its redirect URI and `<KIPITFIT_APP_URL>/` as its post-logout one. |
| `KIPITFIT_LOCAL_LOGIN` | `true` | `false` hides the password form and refuses password and passkey sign-in, setup, invites and resets, and ends the sessions they made: the provider is the only way in. Linking an account made before still takes its password or a passkey, once. Needs an issuer. |

**Signing in with kipitid.** The first sign-in makes the account, keyed by the provider's issuer and subject
(`users.issuer`, `users.subject`). The `groups` claim makes the person admin (`admin` or `kipitfit:admin`) or not, for
that session only (`sessions.admin`): kipitid says admin only after a second factor, so a password-only session stays
a member, and a sign-in that no longer says admin ends it in every session. This holds with any provider: whoever
its `groups` claim puts in `admin` or `kipitfit:admin` is a kipitfit admin, so with another IdP make sure only your
admins can be in those groups. Signing out of kipitfit signs out of the
provider too. kipitid doesn't verify emails yet, so a first sign-in with the email of an account made here never
links the two by itself: it lands on "Link your existing account", which waits 5 minutes, in that browser only, for
that account's password or one of its passkeys. Either links the account to kipitid once, as the same account with
its workouts; from then on it signs in at kipitid only (its password and passkeys here are deleted, and its other
sessions end), and kipitid's groups decide whether it is admin, as for any account kipitid signs in. Wrong passwords
count against the IP like failed sign-ins, and against the account: 5 in 15 minutes from any address, then
`too_many_attempts`; "Don't link, cancel" leaves the account as it was. Each link is logged (`account linked to the
sign-in provider`). shortcut: the waiting sign-in is kept in memory (the kipitid client module), so a restart forgets
it, and fit stays one process anyway. An account kipitid made has no password and signs in only there (password sign-in refuses it, and a reset sends
nothing for it): its passkeys are kipitid's
(the account page links there, `/api/passkeys` answers `passkeys_at_provider`), and deleting it needs a sign-in at
kipitid in the last 10 minutes, going by the ID token's `auth_time`, else `reauth_required` and the page offers
"Sign in again" (`prompt=login`).

**Friends and profiles from kipitid.** When the issuer is kipitid (its discovery names `kipitid_changes_endpoint`),
kipitfit keeps a copy of its world: it pulls kipitid's changes at start, every 5 minutes and when kipitid pokes
`POST /api/kipitid/poke` (public, it carries nothing: set it as the client's `poke` URL), and the sync is the only
writer of the friendships. Every person of the world is a user here, with no email until they sign in ("not on
kipitfit yet" in friends lists and the admin's members). Friend requests, accepts and removals go to kipitid, and
answer `kipitid_failed` (503) when kipitid doesn't take them. The name, language, unit and visibility of an account
kipitid made are kipitid's: Settings link to its account page ("Profile and account") instead of the profile form,
and `PATCH /api/me` refuses them (`profile_at_provider`); plates and notifications stay here. The link opens
`<issuer>/account?from=<client ID>`, so kipitid's page links back to kipitfit. A ban or a sign-out everywhere at
kipitid ends the sessions here, and a sign-in kipitid made before it (one waiting to link, say) starts none
(`sign_in_revoked`); a session such a sign-in started anyway (`sessions.auth_at` before it) ends at its next use,
and a ban's never comes back once it is lifted. Signing out of one kipitid session (one browser, or another app) ends
only the sessions signed in from it (`sessions.sid`, the ID token's `sid`) and those that kept none, by the time they
were made here or signed in at kipitid; the sign-ins from the person's other kipitid sessions still start sessions. A deletion
there deletes the user here. On its first sync kipitfit pushes the friendships between accounts already
linked; linking an account later pushes its friendships (the person the sync had made for it gives way, their
friendships moving onto the account). A linked account's profile is kipitid's from then on. When kipitid's visibility
is wider than the account's (or not known yet at the link), the workouts that followed the account's keep it, so the
link shows them to no one new; same or narrower, they keep following the profile. Linking at another provider leaves
the profile here. An account the provider made while it wasn't kipitid is settled the same way once it is. A link kipitid doesn't take holds but signs no one in
(`kipitid_failed`): the next sign-in at kipitid finishes it first.
Friend requests and accepts push to the browsers from the sync, wherever they were made (another app's too), unless
older than 15 minutes (a snapshot storing old ones again). Deleting the account only leaves kipitfit: everything of
yours here goes, but you stay a person of the world with your friendships (the account is kipitid's to delete). If
kipitfit can't reach the issuer at start to tell whether it is kipitid (kipitid deployed alongside, its certificate
not ready yet), it waits for it, logging each wait, and doesn't start if it still can't after 2 minutes; nor does a
database kipitid's sync wrote, with no issuer or one that isn't kipitid.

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
"Exercise data by RepDB (repdb.co)", which kipitfit shows on **Settings → About**.

## Architecture

Clean architecture: dependencies point inward, `domain` has no framework imports. depguard in `.golangci.yml`
enforces the layers.

```
cmd/kipitfit/              composition root: wire(), the HTTP server, `kipitfit pack import`
internal/
  domain/                  entities, repository and service ports, coded errors, shared rules
  usecase/                 the logic, one Service per area: auth, exercises, library, routines, workouts, records
  infrastructure/
    sqlite/                bun models, repositories, goose migrations (WAL, one connection, snapshot before upgrades)
    media/                 S3-compatible bucket for pack pictures (minio-go), and an in-memory one for tests
    exercisedb/            the built-in exercise library (free-exercise-db, embedded)
    pack/                  readers for vendor exercise packs (RepDB)
    security/              bcrypt password hashing
  delivery/http/           handlers, sessions, the login limiter, security headers
  config/                  KIPITFIT_* settings
web/                       React app (src/features/<area>, src/lib); web/embed.go embeds web/dist
                           Its friends, kudos and comments UI is the shared @kipit-labs/social package
```

Adding a feature usually means: an entity or port in `domain`, a service in `usecase`, an adapter in
`infrastructure`, and a handler in `delivery/http`, wired in `cmd/kipitfit/main.go`.

## API

JSON over HTTP with a session cookie (`kipitfit_session`, 30 days). Mutations from another origin are refused.
Errors answer `{"error": "...", "code": "...", "params": {...}}`; the app shows `errors.<code>` from its catalogs.
`optional` routes answer signed-out callers too, as someone who sees only `public` workouts: a shared link opens
without an account. The page `/workouts/{id}` of a `public` workout carries Open Graph and Twitter tags (title,
summary, `card.png`, URLs from `KIPITFIT_APP_URL`), so chat apps show a preview.

| Method | Path | Auth | Does |
|---|---|---|---|
| GET | `/api/health` | none | 204 when up. |
| GET | `/api/auth/state` | none | `{setupRequired, registrationOpen, passkeys, mail, oidc?, localLogin, account?, user?}`; `oidc` is the provider's issuer URL, `account` its account page (`<issuer>/account?from=<client ID>`) when it is kipitid. |
| POST | `/api/auth/setup` | setup token | `{setupToken, email, name, password}`: creates the first admin and signs in. |
| POST | `/api/auth/login` | none | `{email, password}`: signs in. 10 failures per IP per 15 minutes, then 429; signing in doesn't clear them. |
| POST | `/api/auth/passkey/begin` | none | Starts a passkey sign-in: `{ceremony, options}`, options for `navigator.credentials.get`. `400` `passkeys_off` at an IP address. |
| POST | `/api/auth/passkey/finish` | none | `{ceremony, credential}`: signs in the passkey's owner; `401` `passkey_unknown`. Same limiter as sign-in. |
| POST | `/api/auth/register` | none | `{email, name, password}`: creates an account and signs in; `403` `registration_closed` unless `KIPITFIT_REGISTRATION_ENABLED` (and before the admin exists). Same limiter as sign-in. |
| POST | `/api/auth/logout` | none | Ends the session: `204`, or `200` `{redirect}` for a session signed in at the provider, where the page sends the browser to sign out there too. |
| GET | `/api/auth/oidc/start` | none | `?next=/page`: sends the browser to the provider to sign in; `&prompt=login` asks it to check who it is again. |
| GET | `/api/auth/oidc/callback` | the provider's code | Signs in or makes the account, then lands on `next`; the email of an account made here lands on `/link-account`; a failure lands on `/?error=<code>`. A refused or expired sign-in counts against the IP like a failed password sign-in (then `too_many_attempts`): each code fit redeems counts at the provider against fit's own address. |
| GET | `/api/auth/oidc/link` | the waiting sign-in's cookie | `{email, passkeys}` of the sign-in waiting in this browser to be linked (`passkeys`: whether one can link it, with local login off too); else `400` `link_expired`. |
| POST | `/api/auth/oidc/link` | the waiting sign-in's cookie | `{password}` of the account with that email: links it to the provider and signs in (the user, and the session cookie). `401` `invalid_credentials` keeps the sign-in waiting and counts against the IP like a failed sign-in, and against the account (5 in 15 minutes, then `429` `too_many_attempts`). |
| POST | `/api/auth/oidc/link/passkey/begin` | the waiting sign-in's cookie | A passkey prompt, as `/api/auth/passkey/begin`, with local login off too. |
| POST | `/api/auth/oidc/link/passkey` | the waiting sign-in's cookie | `{ceremony, credential}`: links with one of the account's passkeys, as `POST /api/auth/oidc/link` does with its password; another's answers `401` `passkey_unknown`. |
| DELETE | `/api/auth/oidc/link` | none | Don't link: forgets the waiting sign-in. `204`. |
| POST | `/api/auth/forgot` | none | `{email}`: mails a one-hour reset link if an account uses it; `204` either way. 3 per address and 30 per IP an hour, then 429. `400` `mail_off` without SMTP. |
| POST | `/api/auth/reset` | none | `{token, password}`: sets the new password, signs out every session and signs in; `400` `invalid_reset`. Same limiter as sign-in. |
| POST | `/api/invites/accept` | invite token | `{token, name, password}`: creates the invited account and signs in. |
| GET | `/api/me` | session | The signed-in user. |
| PATCH | `/api/me` | session | `{name?, language?, unit?, visibility?, plates?, pushMuted?}` (`plates` `{barG, platesG}`: the bar and plate sizes you own, `plates_invalid` outside a 0–100 kg bar and 1–20 sizes; `null` on the user is the standard set of their unit): visibility (who sees your workouts) `private`, `friends` (the default) or `public`; language `""`, `en` or `fr`; unit `kg` or `lb`; `pushMuted` the notification kinds turned off (`rest`, `kudos`, `comment`, `friend`; `push_kind_invalid`). Connected to kipitid, an account it made edits its name, language, unit and visibility there: `403` `profile_at_provider`. |
| DELETE | `/api/me` | session | `{password}` (`""` for an account kipitid made, which needs a fresh sign-in there instead: `reauth_required`): deletes your account and everything of yours (workouts, routines, exercises, measurements, friendships, kudos, comments, devices) and signs you out; connected to kipitid, you stay a person of its world, with your friendships, not on kipitfit anymore. `wrong_password` (counts against the IP like a failed sign-in); `last_admin` while you're the only admin and others remain (not for an account kipitid made admin: its groups name the next). |
| GET | `/api/sessions` | session | Your signed-in browsers, last used first: `[{id, userAgent, createdAt, lastSeenAt?, current}]`. |
| DELETE | `/api/sessions/{id}` | session | Signs that browser out; this one's clears the cookie. |
| DELETE | `/api/sessions` | session | Signs out every browser of yours but this one. |
| GET | `/api/passkeys` | session | Your passkeys: `[{id, name, createdAt, lastUsedAt?}]`. |
| POST | `/api/passkeys/begin` | session | `{password}`: starts adding a passkey, `{ceremony, options}` for `navigator.credentials.create`. Wrong passwords count against the sign-in limiter. |
| POST | `/api/passkeys` | session | `{ceremony, name, credential}`: keeps the passkey (`201`); `400` `passkey_refused`, `passkey_expired`. |
| DELETE | `/api/passkeys/{id}` | session | Removes one of yours. |
| GET | `/api/admin/invites` | admin | Pending invites, newest first. |
| POST | `/api/admin/invites` | admin | `{email}`: returns the invite with its `link`, shown only once, and `emailed`: whether it went out by email (in the admin's language). |
| DELETE | `/api/admin/invites/{id}` | admin | Revokes an invite. |
| GET | `/api/admin/users` | admin | Every account, by name: `[{id, name, email, isAdmin, createdAt}]`. |
| PUT | `/api/admin/users/{id}/admin` | admin | Makes that member admin: they invite people and make others admin too. |
| GET | `/api/exercises` | session | The library and your own exercises, by name, without instructions. Search and filters run in the app. |
| GET | `/api/exercises/{id}` | session | One exercise with its instructions. Another user's exercise is a 404. |
| POST | `/api/exercises` | session | `{name, kind, category?, equipment?, primaryMuscles, secondaryMuscles?}`: creates your own exercise. |
| PATCH | `/api/exercises/{id}` | session | Same fields, all optional. Library exercises answer 403 `library_exercise_readonly`. |
| DELETE | `/api/exercises/{id}` | session | Deletes your own exercise; one a routine or workout uses is archived instead: hidden from the list, still in routines, its GET says `archived: true`. |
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
| PUT | `/api/workouts/{id}` | session | `{title, notes?, visibility?, routineId?, startedAt, endedAt, exercises: [{exerciseId, superset?, notes?, sets: [{type, weightG?, reps?, rpe?, durationS?, distanceM?}]}]}` under the ULID the phone made at start: creates the workout, or replaces it, so a retried finish saves once. Values follow the exercise kind; `rpe` 6–10 by 0.5. Returns it with `volumeG` (weight × reps of the non-warm-up sets; under bodyweight exercises your bodyweight of the day counts too, added or less the assistance, for you only) and the `records` it beat (`{exerciseId, kind, value, previous, exercise, set, …}`; `set` −1 for a workout total). `visibility` `""` (the default) follows your profile's. Another user's id is a 404. |
| GET | `/api/workouts?after=` | session | `{workouts, next?}`: 20 workouts with their exercises, sets and `records`, newest first; pass `next` as `after` for the next page. |
| GET | `/api/workouts/{id}` | optional | One workout with its exercises, sets and `records`. Someone else's when its visibility (its own, else its owner's) lets you see it, with its `owner` `{id, name}`; else 404. Signed out, only `public` ones. |
| GET | `/api/workouts/{id}/card.png` | optional | A `public` workout's 1200×630 link preview, in its owner's language and unit; else 404. Cached 5 minutes. |
| DELETE | `/api/workouts/{id}` | session | Deletes a workout; records are worked out from what's left. |
| POST | `/api/workouts/{id}/routine` | session | `{name?}`: a new routine of yours from a workout you may see (yours or a friend's), named after it unless `name`: its exercises, supersets and notes, each set a target (reps as min and max). Someone else's custom exercise becomes yours of the same name, made the first time. `201` with the routine. |
| PUT DELETE | `/api/workouts/{id}/kudos` | session | Gives or takes back your kudos on a workout you may see (yours too); 204 either way. Workouts carry `kudos`, `comments` (counts) and `kudoed`. |
| GET POST | `/api/workouts/{id}/comments` | optional (`GET`) | The comments on a workout you may see, oldest first: `{id, author: {id, name}, body, createdAt}`; `POST {body}` adds one (1–1000 characters; `comment_empty`, `comment_too_long`, `invalid_body`). |
| DELETE | `/api/workouts/{id}/comments/{commentId}` | session | Its author or the workout's owner deletes a comment; anyone else gets 404. |
| GET | `/api/feed?after=` | session | Like `/api/workouts`: your friends' workouts they share with friends or everyone, newest first, each with its `owner` and the `records` it beat in its owner's history. Never yours. |
| GET | `/api/social/connections` | session | `{friends, incoming, outgoing}`: people (`{id, name}`, never an email), newest first. |
| PUT | `/api/social/friends/{id}` | session | Sends a friend request, or accepts theirs: `{relation}`, `outgoing` or `friends`. `self_friend` for yourself. |
| DELETE | `/api/social/friends/{id}` | session | Unfriends, cancels a request or declines one; 404 when there is none. |
| GET | `/api/people/not-joined` | session | The ids of your friends and requests not on kipitfit yet (connected to kipitid). |
| GET | `/api/social/people/{id}` | optional | `{user, visibility, relation, canView}`: a user as you see them; `relation` `none`, `self`, `friends`, `outgoing` or `incoming`. Signed out, 404 unless their workouts are `public`. |
| GET | `/api/users/{id}/workouts?after=` | optional | Like `/api/workouts`, the user's workouts you may see: all yours, a friend's `friends` and `public` ones, anyone else's `public` ones. |
| GET | `/api/measurements` | session | Your body measurements, oldest first: `{id, kind, value, measuredAt}`. `kind` `weight` (grams), `body_fat` (tenths of a percent), or a length in millimetres: `neck`, `chest`, `waist`, `hips`, `arm_l`, `arm_r`, `thigh_l`, `thigh_r`, `calf_l`, `calf_r`. |
| POST | `/api/measurements` | session | `{kind, value, measuredAt}`: adds one (`measurement_kind_invalid`, `measurement_value_invalid` above 1 t, 100 % or 3 m, `measurement_date_invalid` more than a day ahead). |
| DELETE | `/api/measurements/{id}` | session | Deletes one of yours; anyone else's is 404. |
| POST | `/api/import/preview` | session | Multipart `file` (a Hevy or Strong CSV, ≤ 10 MB, else `file_too_large`), `unit` (`kg`/`lb`: Strong's unlabelled weights), `tz` (IANA, the phone's): `{source, workouts, new, exercises: [{name, sets, exercise, kind}]}`, `exercise` `null` for a new custom one of `kind`. `import_format`, `import_empty`. |
| POST | `/api/import` | session | The same form plus `mapping` (JSON `{name: exerciseId or ""}` for a new exercise, the names whose match you changed): imports the workouts not in your history yet (same start minute), private. `{imported, skipped, exercises}` (created); the picks are kept for the next import. |
| GET | `/api/export.csv?tz=` | session | Your workouts as a Hevy CSV download (`weight_kg`, `distance_km`), local times in `tz` (IANA, UTC when none): what Hevy, Strong and `/api/import` read. |
| GET | `/api/export.json` | session | Everything kipitfit keeps of you as a JSON download: `{exportedAt, account, exercises (your own), routines, workouts, measurements}`; no password or sessions. |
| GET | `/api/push` | session | `{publicKey, devices: [{name, endpoint, createdAt}]}`: the VAPID key browsers subscribe with, and your browsers that get notifications. |
| PUT | `/api/push/subscription` | session | `{name, endpoint, keys: {p256dh, auth}}` (the browser's `PushSubscription.toJSON()` and a device name): this browser gets your notifications (kudos, comments, friend requests), in your language. Only known push services (`push_endpoint_invalid`). |
| DELETE | `/api/push/subscription` | session | `{endpoint}`: that browser of yours stops getting them. A browser its push service says is gone is dropped too. |
| PUT | `/api/push/rest` | session | `{endsAt, endpoint}`: pushes "rest over" to that browser of yours at `endsAt` (within the hour: `rest_end_invalid`), replacing your last one. The app asks when it goes to the background mid-rest. Kept in memory: a restart drops it. |
| DELETE | `/api/push/rest` | session | Calls your rest push off; 204 when there was none. |
| GET | `/api/previous?exercise=a,b,c` | session | `{exerciseId: [sets]}`: each exercise's sets in your latest workout that has it, one list per time it appears there, in order (at most 50 exercises). |
| GET | `/api/bests?exercise=a,b,c` | session | `{exerciseId: {kind: value}}`: your current bests, for spotting records while logging (at most 50 exercises; never-done ones left out). |
| GET | `/api/stats?from=<RFC 3339>` | session | each workout since `from` (≤ 400 days back), oldest first: `{id, startedAt, endedAt, volumeG, sets, muscles: {muscle: working sets}}` |
| GET | `/api/library` | session | `{pack, media}`: the imported pack (`name`, `version`, `credit`, `creditUrl`), `null` for the built-in library; whether a media bucket is set. |
| GET | `/api/media/{key}` | session | A pack picture from the bucket (`media` keys of an exercise), cached for a year. |

Passwords: 10 characters minimum, 72 bytes maximum (bcrypt).

## Development

`make test`, `make lint`, `make build` (binary in `bin/`), `make docker`. `make cover` runs every Go test with the race
detector and fails under `COVERAGE_FLOOR`; CI runs it. The end-to-end journeys in `cmd/kipitfit/*_test.go` drive the
real wiring over HTTP on a fresh SQLite database (media in memory), and `routes_test.go` lists who may call each route. `make e2e` builds the app and runs the UI tests (`web/e2e`) with
Playwright in its Docker image: WebKit at iPhone size and desktop Chromium, on the real binary and a fresh database. Rules for contributors (and Claude) are in
[CLAUDE.md](CLAUDE.md).

## License

MIT. The built-in exercise library comes from [free-exercise-db](https://github.com/yuhonas/free-exercise-db) by
yuhonas (Unlicense); see [internal/infrastructure/exercisedb/NOTICE.md](internal/infrastructure/exercisedb/NOTICE.md). Imported packs keep their own
licences.
