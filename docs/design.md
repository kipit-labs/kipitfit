# kipitfit design

A self-hosted workout tracker in the spirit of Hevy: plan routines, log every set at the gym, see your records and
progress, and follow your friends' training. Built on the kipitiny pattern: one Go binary, SQLite, the React app
embedded.

| Topic | Decision |
|---|---|
| Backend | kipitiny pattern: Go, SQLite, bun, goose |
| Social | friends + feed, kudos, comments |
| Exercises | open dataset seed, or an imported pack with pictures; + custom |
| v1 extras | Hevy/Strong import, body measurements, supersets + set types, plate calc + 1RM |
| Languages | English + French from day one |
| UI | `@kipit-labs/kipitidy`; friends, kudos and comments from `@kipit-labs/social` |
| Deploy | homelab k3s, ArgoCD |
| Sign-up | invite-only, or open when the hoster enables registration (as kipitrek) |
| Units | kg and lb |

## Screens

Mobile first, installed as a PWA. Teal (#3dd6b0) is kipitfit's colour: its slot among the ten kipit-labs dots (the
kipit-labs site's `projects.ts`; coral is kipitrek's, yellow kipitiny's). Other dots each mark one kind of set, so
colour carries meaning on the set table: **W** warm-up (left out of volume and records), **D** drop set, **F** to
failure, **PR** personal record.

Navigation (kipitidy's `AppShell`): a sidebar with Train (Workout, Routines, Programs, History, Exercises), Progress
(Stats, Body), Social (Feed, Friends) and Account (Settings, Admin for admins), icons only from `md`, in full from
`lg`; on phones a bottom tab bar with Workout, History, Stats, Feed and Settings, the other pages one tap away on the
one they belong to (Programs and Exercises on Workout, Body on Stats, Friends on Feed, Admin on Settings). The nav is
one landmark named "Main", after a "Skip to content" link; a pending friend request is counted on Friends (on phones,
on Feed), for screen readers too.
The running workout (title, time, rest timer) sits in the sidebar's footer from `lg`, else in one bar at the bottom of
the page, over the tabs on phones. Pages grow to `max-w-6xl` from `md`, forms and settings to `max-w-2xl`, feeds and
lists to `max-w-3xl` (the route's `handle.width`); from `lg` pages with a second column grow with it.

From `lg` (phones and tablets keep the stacked pages): the live workout's stats, rest timer, Finish and a list to jump
to an exercise sit in a sticky rail beside the exercises; Stats has its week as cards across, a taller chart, the
calendar beside the sets per muscle; an exercise's chart and records sit beside its details and instructions, its
history in a table below (tabs below `lg`); a workout's sets beside its records (grouped by exercise) and comments;
History is a table sorted by any column; the feed has your week and your friends beside it, a profile its numbers
across; the routine editor keeps name, folder and notes in a sticky column beside the exercises; Body has its chart
and a history table beside the form. On a keyboard, Enter on a set's last field ticks it and moves
to the next row. Sheets are bottom sheets on phones, dialogs
(or a side panel for the exercise picker) from `md`. Settings (once "Me") has Profile (connected to kipitid,
read-only with a link to its account page), Training, Notifications, Account and Data, and a page of its own for Security (the
ways to sign in, devices, agents, deleting the account); Admin (members, invites, the audit log) is its own page, for admins.

- **Feed** — friends' finished workouts, newest first, paged like kipitrek's feed: title, time, volume, records, the
  first exercises with their set count, kudos and comments under each.
- **Workout (routines)** — "Start empty workout", then routines grouped in folders (Push · Pull · Legs). Each card
  lists its exercises and when it was last done. Starting one copies it into a live workout; the routine itself never
  changes unless you ask on finish.
- **Programs** — the list, where the one you follow stands, start and stop; the editor takes a name, a number of weeks and
  the week's routines in order. Following one, the Workout page opens on today's workout with its own start button.
- **Live workout** — the screen that matters. Header: elapsed time, volume, sets, Finish. Per exercise a set table
  (set type, previous, kg, reps, ✓) where "previous" is last time's set of the same type and rank (working set 2 ← last working set 2, never a warm-up; an exercise done twice, its second card ← its second time). Ticking a set starts the rest
  timer (−15 s / +15 s / skip) and checks for a record on the spot (e.g. "PR · e1RM 111.0 kg"). Supersets are grouped
  with one rest after both.
- **Plate calculator** — a barbell exercise of the live workout shows the bar drawn with the plates for its next set; a
  tap opens it large: the weight up or down by the smallest plates, what can't be loaded, and the warm-up ramp
  (20×10 · 60×5 · 90×3 · 115×2), each set shown on the bar. Uses the plates you own, set there or in Settings.
- **Finish** — summary (time, volume, vs last), new records, title, notes, who can see it, and optionally write today's
  weights or set list back into the routine.
- **Exercise** — history, records (best e1RM, heaviest weight, best set volume), rep records, and a chart switchable
  between e1RM, heaviest weight, session volume and reps.
- **Progress** — workouts per week, training-days calendar, sets per muscle over 30 days, bodyweight trend.

## Features in v1, and what waits

### Log a workout
- Start empty or from a routine; add, reorder, swap or remove exercises mid-session.
- Set table with "previous" values, kg/lb, reps, optional RPE, notes per exercise.
- Set types: normal, warm-up, drop, failure; supersets of 2+ exercises.
- Exercise kinds: weight × reps, reps only, weighted bodyweight, assisted bodyweight, duration, distance + duration.
- The next weight suggested from the last sessions (see "Next weight"), with a step per exercise; it can be turned off.
- Rest timer per exercise, adjustable live; push notification when it ends with the app in the background.
- Works with no signal: the live workout lives on the phone and syncs on finish.
- Edit or delete past workouts; records recompute.

### Plan
- Routines with target sets, reps or rep range, weight, rest.
- Folders to group routines.
- Save a finished workout as a new routine; on finish, update the routine's weights or set list.
- Duplicate a friend's routine from their workout.
- Programs: routines in order over several weeks, one followed at a time (see "Programs").

### Exercises
- Library seeded from an open dataset (all 876 exercises of free-exercise-db, Unlicense): name, category, equipment,
  level, primary and secondary muscles, instructions. Names are English and French (`name_fr`, kipitfit's own
  translation in `exercisedb/names_fr.json`, gym French: "Développé couché", but "Curl" and "Squat"); instructions stay
  English. Muscles, equipment, categories, kinds and levels are translated. The app shows the French name in French
  when there is one (custom exercises have one name); the share card uses the owner's language; exports keep the
  English name; imports match either.
- Search (words in any order, case and accents ignored) and filters by muscle, equipment and category, run in the app
  over the whole list, against both names, sorted by the name shown; custom exercises per user (name unique per user,
  case-insensitive). Library rows are read-only.
- Pictures come from an exercise pack (see "Exercise media"); without one, a row shows its equipment icon.
- Per exercise: history, records, rep records 1–12, chart.

### Progress
- Records: best e1RM, heaviest weight, best set volume, best session volume, most reps; shown live while logging.
- Workouts per week, streak calendar, sets per muscle.
- Body measurements (bodyweight, body fat %, waist, chest, arms, thighs…) with charts.
- What your best e1RM says you could lift for 1 to 10 reps, on the exercise's records.

### Friends
- As in kipitrek: you share your profile link (or ID); a friend opens it or pastes it on the Friends page and sends a
  request; adding back accepts it. Profiles show a name, never an email.
- Friend requests, accepted both ways.
- Profile visibility: private, friends (the default), public; each workout can override it on finish or edit. A friend
  sees `friends` and `public` workouts, anyone else `public` ones only. A friend's workout opens read-only, its records
  worked out from its owner's history.
- Connected to kipitid, its visibility holds here too unless the person picks another for kipitfit (kipitid's rule, its
  `docs/design.md`, "Visibility per app"). `users.visibility` is the one in force, all the queries read. Upgrading,
  syncing, linking and leaving never show workouts to more people, unless the account follows kipitid:
  `TestVisibilityNeverWidens` tries every mix.
- Feed of friends' workouts, kudos, comments.
- Public link to a workout with an Open Graph card.
- Blocks (kipitid's rule, its `docs/design.md`): from someone's page, undone there or on the Friends page. Neither sees the
  other's workouts, kudos and comments; the person blocked finds someone private who isn't their friend, and nothing says
  why. Their new friend request waits, unseen and unannounced. Signed out, a public workout stays public.
  `TestReadsRespectBlocks` runs every read of other people through `socialtest.RunBlocked`, and fails on a route it doesn't list.
- Pictures are kipitid's, shown wherever a person is, to the signed-in; without one, the avatar drawn
  from their id at kipitid (`avatarId`), the same in every app, or from their id here when they aren't kipitid's.

### Account and data
- The shared accounts module of kipitid and its pages (`@kipit-labs/accounts`): email + password, passkeys,
  authenticator apps and recovery codes, sessions list, members and bans, the audit log (kept a year); admin pages need
  a second factor, unless the hoster turns that off (`KIPITFIT_ADMIN_MFA=false`).
- Invite-only by default: the first account is admin (it needs the setup token), then admins invite by link (emailed
  when SMTP is set, else copied). `KIPITFIT_REGISTRATION_ENABLED=true` opens a sign-up page to anyone, as kipitrek's
  `REGISTRATION_ENABLED`; with no mail yet the account signs in at once.
- English and French, picked per account; emails go out in it.
- Import Hevy and Strong CSV with an exercise-matching step.
- Export everything as CSV (Hevy columns) and JSON.
- Delete account and all data.

### Later, not in v1
Programs with weekdays, lighter weeks or a skipped workout, public follow and discovery,
leaderboards, Apple Health / Google Fit sync (needs a native wrapper), watch app, coach/client accounts, a Postgres store
behind the same interface.

### AI agents
`/mcp` is an MCP server (`internal/delivery/mcp`, the official Go SDK, stateless) over the same use cases (#94). The
accounts module lets agents in with OAuth and serves its metadata under `/.well-known/`: kipitfit stores the agents
(`agents`, `agent_tokens`) and names the scopes, `read` and `write`, which decide the tools an agent is told of. Weights
there are in kg, lengths in cm and body fat in %, converted from the stored integers: an agent mistakes grams. Tools reach
the person's own data only, not the friends' workouts they may see in the app; nothing deletes, and none is about the
account or admin.

### Exercise media
- No pictures ship with kipitfit: the ones worth having (faceless illustrations or animations, the target muscle
  highlighted) are licensed, and their licences forbid republishing them. free-exercise-db's photos show real faces
  and trace back to Bodybuilding.com, so they aren't used. Each deployment imports its own **pack**: a vendor's ZIP with
  an exercise list and its pictures.
- `kipitfit pack import <pack> [ZIP or URL] [--sha256 HEX]`, a subcommand of the same binary (so it runs in the
  distroless image, e.g. `kubectl exec deploy/kipitfit -- /kipitfit pack import repdb-free`). It uploads the pictures
  to an S3-compatible bucket (RustFS, MinIO, R2…), skipping keys already there, so a re-run resumes; then, in one
  transaction, it makes the pack's exercises the library. Adapters: `repdb-free` (RepDB's free tier, downloaded from
  repdb.co, 708 exercises, flat start/peak stills, credit "Exercise data by RepDB (repdb.co)" shown on Settings → About).
  Paid RepDB and ExerciseDB adapters come from their preview bundles; slugs are `<vendor>:<id>`, so moving from the
  free to the paid RepDB keeps every exercise's id.
- **The pack replaces the library.** A pack's names, muscles and instructions describe its own pictures; matching
  them to free-exercise-db by hand would be guesswork. free-exercise-db stays the built-in library of deployments
  without a pack; once a pack is imported, the boot sync no longer brings it back. Routines and workouts on a built-in
  exercise move to the pack exercise with the same name (case, spaces and punctuation ignored) **and the same kind**,
  so targets and logged sets still fit. Every old library exercise is archived, never deleted: hidden from the list,
  still shown where it's used, and still valid for a workout that was under way on a phone during the import. Custom
  exercises are untouched. A pack exercise named like a built-in one (same matching) takes its French name.
- The pack's muscles, equipment and categories map onto kipitfit's keys (RepDB's 30 muscles onto 18, adding
  `hip_flexors`; its ~70 pieces of equipment onto 11: bars and rings you hang from count as body weight, every
  `*_machine` as a machine). The kind is guessed with the same rules as the built-in library.
- Keys are `packs/<pack>/<version>/<file>`: a new pack version gets new keys, so a key's content never changes.
  `GET /api/media/{key}` streams from the private bucket behind the session (licensed, in-app use), with the object's
  ETag and `Cache-Control: private, max-age=31536000, immutable`; only `packs/` keys, images and videos are served (any
  other type goes out as `application/octet-stream`), so the CSP stays `'self'`. Without `KIPITFIT_S3_ENDPOINT`,
  media is off and everything shows equipment icons; a picture that fails to load falls back the same way.
- UI: a 40 px thumbnail (the first frame) in the library, the picker and on live-workout cards (tapping it opens the
  exercise); on the exercise page the frames loop every 900 ms with a pause button, one still frame under
  `prefers-reduced-motion`.

## Architecture

Same layers and rules as kipitrek (see `AGENTS.md`): dependencies point inward, enforced by depguard. Entities and ports
are in `internal/domain`, the logic in `internal/usecase/<area>`, adapters in `internal/infrastructure`, handlers in
`internal/delivery/http`; `cmd/kipitfit` wires them.

```
cmd/kipitfit/        main.go: config, open db, wire, serve; pack.go: `kipitfit pack import`;
                     leave.go: `kipitfit leave-kipitid`
internal/
  config/            env → Config (KIPITFIT_*)
  ids/               ULIDs
  domain/            entities, repository and service ports, coded errors, shared rules
  usecase/           users, exercises, library, routines, workouts, records, social, measurements, imports, exports
  infrastructure/
    sqlite/          bun models and repositories; WAL, 1 conn, goose, pre-migrate snapshot
      migrations/    00001_init.sql …
    exercisedb/      embedded seed JSON + loader
    media/           S3 bucket for pack pictures
    pack/            exercise pack readers (repdb-free)
    importer/        Hevy / Strong CSV parsers, Hevy CSV writer
    mail/            verification + invite emails            (later)
    webpush/         Web Push sender (RFC 8291 + VAPID, stdlib)
  delivery/http/     net/http ServeMux, JSON, the accounts module's routes and session check (accountshttp)
web/                 React app, go:embed web/dist
  src/features/      one folder per area: workout, live (the live-workout store, persisted on device), routines,
                     exercises, history, progress, me, feed, auth, layout
  src/lib/           what several features share: API client, units, records
```

### Stack
- Go 1.26, `net/http` ServeMux patterns, `log/slog`.
- SQLite via `modernc.org/sqlite` (no CGO), bun queries, goose migrations.
- Accounts from kipitid's shared accounts module (bcrypt passwords, hashed session tokens, limiters, passkeys with
  `go-webauthn`, TOTP sealed with AES-GCM under `KIPITFIT_SECRET_KEY`), as in every kipit app.
- Web Push from kipitiny: RFC 8291 encryption and a VAPID token signed with the stdlib, the key pair made on first use
  (`settings`), only known push services as endpoints.
- React 19 + Vite + TypeScript, Tailwind v4, `@kipit-labs/kipitidy` imported per file.
- TanStack Query for server data, react-router, recharts (through the kit's chart) for charts.
- react-i18next with `en.json` + `fr.json` (French plurals need `_many`); API errors carry a `code`; tests fail on a
  missing key, as in kipitrek.
- PWA: manifest with PNG icons (maskable and Apple's), a hand-written service worker (`web/public/sw.js`, no
  build plugin): pages network first, else the last `index.html`; hashed `/assets` from the cache; `GET /api` network
  first for up to 4 s, else its last answer (cleared on sign-in and sign-out; media and exports left out), else a
  `503 offline` the app translates. The screen stays on (Wake Lock) while a workout runs.
- Image `ghcr.io/kipit-labs/kipitfit`, pinned in the homelab ops repo, synced by ArgoCD on k3s.
- Exercise media in an S3-compatible bucket through `minio-go` (path-style URLs); the homelab's will be the
  cluster-wide RustFS.
- k3s, set up like expense-tracker (PocketBase SQLite): 1 replica, `Recreate`, `/data` on a `longhorn` ReadWriteOnce
  PVC, secrets through proton-pass-sync.
- Backups: the `kipitfit` namespace goes into Velero's `daily-backup` `includedNamespaces`, so Longhorn snapshots reach
  R2 at 02:00 UTC and are kept 7 days. A snapshot of a running SQLite in WAL mode restores like after a power cut,
  which SQLite handles. kipitfit adds no backup code of its own.

## Data model

SQLite STRICT tables, TEXT ULID ids, UTC TEXT times. Weights are stored as integer grams, distance as metres, time as
seconds. No floats in the database, so 92.5 kg is always 92 500 and conversion to lb happens only on display.

| Table | Key columns | Notes |
|---|---|---|
| `users` | email, password_hash, name, unit (kg\|lb), visibility (in force), kipitid_visibility (the last synced, NULL before; the default for an account a sign-in at kipitid made ahead of its sync), visibility_from (kipitid\|link\|app: whose choice), link_visibility (the sync's person's, until the link is settled), language, plates (JSON `{barG, platesG}`, NULL for the unit's standard set), push_muted, suggest_off, link_owed, kipitid_banned, sessions_revoked_at, picture (its version at kipitid), avatar_id (their id at kipitid, for the generated avatar) | the accounts module's account + kipitfit's settings for units, plates and notifications |
| `user_groups`, `identities`, `sessions`, `invites`, `password_resets`, `signups`, `passkeys`, `recovery_codes`, `usernames`, `audit_events` | as the accounts module's `Repo` needs them (migration 00022) | `github.com/kipit-labs/kipitid/accounts`; its contract test (`accountstest.Run`, `RunKipitid`) runs on the store |
| `exercises` | owner_id (NULL = library), slug, name, kind, category, equipment, primary_muscles / secondary_muscles / instructions (JSON), force, level, mechanic | library rows upserted by slug on start when the embedded dataset changes (`meta.exercise_library_version`), never deleted; custom rows per user, archived (`archived_at`) instead of deleted while a routine or workout uses them |
| `exercise_steps` | user_id, exercise_id, step_g | how much a suggested weight moves by, when the user changed it; follows its exercise into a new pack |
| `routine_folders` | user_id, name, position | |
| `routines` | user_id, folder_id, name, notes, position | |
| `routine_exercises` | routine_id, exercise_id, position, superset, rest_s, notes | `superset` = group letter, NULL when alone |
| `routine_sets` | routine_exercise_id, position, type, weight_g, reps_min, reps_max, duration_s, distance_m | targets, all nullable |
| `programs` | user_id, name, weeks, started_at | `started_at` is set on the one followed; a unique index allows one per person |
| `program_days` | program_id, position, routine_id | a week's workouts; one goes with its routine, leaving a hole in the positions |
| `program_sessions` | program_id, week, day, workout_id (unique) | the days done since the start; goes with its workout |
| `workouts` | id (made on the phone), user_id, routine_id, title, notes, started_at, ended_at, visibility, volume_g | client ULID makes finish idempotent when the network drops; `visibility` NULL follows the owner's |
| `workout_exercises` | workout_id, exercise_id, position, superset, notes | |
| `sets` | workout_exercise_id, position, type, weight_g, reps, rpe, duration_s, distance_m | rpe stored ×10 (8.5 → 85); "previous" joins workouts by exercise and start; records are worked out from the sets, not stored (see Records) |
| `measurements` | user_id, kind, value, measured_at | one row per value, in the kind's base unit (grams, tenths of a percent, millimetres); kinds: weight, body_fat, neck, chest, waist, hips, arm_l/r, thigh_l/r, calf_l/r |
| `friendships` | user_a, user_b, requested_by, accepted_at | one row per pair (user_a < user_b), like kipitrek |
| `blocks` | blocker_id, blocked_id, created_at | one way; a friendship of the pair goes with it |
| `kudos`, `comments` | workout_id, user_id, body | |
| `push_subscriptions` | user_id, name, endpoint (unique), p256dh, auth | one row per browser; dropped when its push service answers 404/410. `users.push_muted` (JSON) lists the kinds turned off |
| `settings` | key, value | the instance's own values: the VAPID key pair (`webpush`), how far kipitid's sync got (`kipitid_cursor`), the kipitid the app left (`kipitid_left`) |
| `import_mappings` | user_id, name, exercise_id | which exercise a name from another app went to, for the next import; goes with the exercise |

## HTTP API

JSON, session cookie. The endpoints built so far are in the README (routines: one `PUT` replaces the whole routine,
simplest for a reorderable editor; `PUT /api/routines/order` reorders folders and routines); planned ones:

| Method | Path | Does |
|---|---|---|
| GET | `/api/exercises` | library + your custom ones, compact; the app searches and filters (876 rows, ~190 kB) |
| POST PATCH DELETE | `/api/exercises/{id}` | custom exercises only |
| GET | `/api/exercises/{id}/progress` | built: records, rep records, and each workout with it (sets, chart values, records beaten) |
| GET | `/api/bests?exercise=` | built: current bests, for live detection |
| GET | `/api/recent` | built: the last 6 sessions of each exercise in your routines and your step for it, what the next weight comes from; no parameters, so the service worker keeps one answer |
| PUT | `/api/exercises/{id}/step` | built: your step for an exercise |
| GET POST | `/api/programs` | built: your programs, each with the furthest day done; no parameters, so the service worker keeps one answer |
| PUT DELETE | `/api/programs/{id}` · `/api/programs/{id}/active` | built: change, delete; start from week 1 (the one followed stops), stop |
| PUT GET | `/api/workouts/{id}` | built; answers carry the `records` the workout beat |
| GET | `/api/stats?from=` | built: each workout since `from` (at most 400 days back) in figures — times, volume, sets, working sets per primary muscle; the phone buckets them into its own weeks and days, so time zones stay on the phone |
| GET POST DELETE | `/api/measurements` | built: body measurements; lengths show in cm, or inches for lb accounts |
| GET | `/api/feed?after=` | built: friends' visible workouts, 20 a page |
| PUT DELETE | `/api/social/friends/{id}` · `/api/workouts/{id}/kudos` | built (kipitid `social` module): request/accept, unfriend; kudos |
| GET PUT DELETE | `/api/social/blocks` · `/api/social/blocks/{id}` | built: the people you blocked; block, unblock |
| GET | `/api/social/people/{id}/picture?v=` | built: their picture, from kipitid |
| GET POST DELETE | `/api/workouts/{id}/comments` | built: a comment goes away by its author or the workout's owner |
| POST | `/api/import/preview` → `/api/import` (multipart) | built: parse and propose exercise matches; then the app sends the file again with the changed picks. Stateless: nothing staged, only the mapping is kept for the next import |
| GET | `/api/export.csv` · `/api/export.json` | built: your workouts as a Hevy CSV (what Hevy, Strong and the import read), or everything as JSON |
| GET PUT DELETE | `/api/push` · `/api/push/subscription` | built: the key and your devices; this browser on or off. Kudos, comments and friend requests push to the workout's owner, in their language, unless muted |
| PUT DELETE | `/api/push/rest` | built: a "rest over" push to this browser at a time, asked when the app goes to the background mid-rest, called off when it comes back |

## Rules of the domain

### Live workout on the phone
Gyms have bad signal. The live workout is a client store (`web/src/features/live`, a pure reducer) saved as JSON to
localStorage after every change, never a server row: a few kB, so IndexedDB isn't worth its API. Starting copies the
routine into it and fetches "previous" once. Finishing queues one `PUT /api/workouts/{ulid}` (plus the routine's
update, if picked) in a localStorage outbox, sent at once and retried with backoff (2 s doubling to a minute) until a
2xx; the outbox is sent again when the app opens and when the signal comes back, and the Workout tab shows Saving /
Will retry. A refusal that retrying won't fix (a 4xx) stays queued with its error until the user retries or discards
it. A reload or a dead battery resumes where you were. One live workout per device: starting another asks to resume or
discard it.

### Rest timer
Stored as `endsAt`, not a countdown, so it survives the screen locking. In the foreground the app beeps and vibrates;
for the background the app asks the server to send a Web Push at `endsAt` (an in-memory timer in core, dropped on
skip). iOS sends pushes only to a PWA added to the home screen.

### Records
e1RM uses Epley, `w × (1 + reps / 30)` in grams rounded half up, for 1–12 reps; above 12 reps the set counts for rep
records only. Warm-up sets count for nothing; drop and failure sets count. What an exercise keeps depends on its kind:

| Kind | Records |
|---|---|
| weight × reps | e1RM, heaviest weight, best set volume (w × r), best workout volume, most reps in a set |
| weighted bodyweight | e1RM and volumes on bodyweight + added weight (no e1RM while no weigh-in exists), heaviest added weight, most reps |
| reps only, assisted bodyweight | most reps in a set, most reps in a workout (less assistance is progress too, but doesn't add up with reps) |
| duration | longest set |
| distance + duration | longest distance, longest set |

Rep records (weight kinds): the heaviest weight lifted for **at least** n reps, n = 1–12, so 100 kg × 5 also counts
for 1 to 4 reps and the table has no holes.

A workout beats a record when its best for a kind is strictly above every earlier workout's (by start time); a tie
isn't a record, and the first workout with a value sets none (else every first workout would be all records). Within
a workout only its best set holds the record, the earliest on a tie.

Records are **worked out from the sets when read**, not stored: core replays an exercise's sets in order
(`ExerciseSets`, one query). So editing or deleting a workout, even an old one, re-ranks every later workout with
nothing to rebuild, and workouts saved before P5 have their records with no backfill. Replaying a few thousand sets
takes milliseconds; a records table is the upgrade if it ever shows. `PUT /api/workouts/{id}` answers with the records
the workout beat; the phone runs the same rules live from the bests it fetched at start, and a Go test and a TS test
share one fixture file (`internal/usecase/records/testdata/records.json`) so both agree.

### Next weight
An exercise started from a routine says what to lift next and why, above its sets ("Try 62.5 kg. All sets hit 12 last
time."). The phone works it out (`web/src/lib/suggest.ts`) from the routine's rep ranges and the last sessions, which the
Workout and Routines pages ask for ahead and the live workout keeps from its start, so it needs no signal. Three cases:

| Last time | Suggested |
|---|---|
| every working set reached the top of its rep range | one step more |
| the last two sessions, at the same weight, each had a set under the bottom of its range | one step less |
| anything else, a skipped set included | the same weight |

- It is only text until "Use" is tapped, which writes the weight in the sets left without ticking any: the fields keep
  last time's weight as their hint, and only a ticked set is saved, counted or a record.
- Working sets are the normal ones and those to failure; warm-ups and drops are left out. A target of `5` is a range
  of 5 to 5. With a working set that has no reps to aim for, or no routine, there is no suggestion.
- When the sets had different weights (a pyramid, back-off sets), it is about the heaviest, and "Use" leaves the others.
- A session of another routine counts only when one of its sets was in today's range: a heavy day says nothing of a
  light one, but squats at 5 × 5 in both A and B follow each other.
- Weighted bodyweight moves the added weight, from none. Assisted moves the help the other way: less is progress. Reps
  only, duration and distance get no suggestion: there is no weight to pick.
- A step is twice the smallest plate you own on a barbell, 2.5 kg or 5 lb on the rest, or the one picked on the
  exercise's page. The weight lands on a whole number of steps, from the bar on a barbell, so it can be loaded; kg and
  lb are worked out in the account's unit. Never less than the empty bar.
- Settings turn it off (`users.suggest_off`).

### Programs
A program is routines in order, the same each week, for a number of weeks. Nothing in a routine or a workout changes.

- It goes by order, never by date: today's workout is the one after the furthest done, so a missed day moves the plan
  and leaves nothing to catch up. Trained today already, the page says so and names the next one.
- The phone works out today's workout (`web/src/lib/programs.ts`) from the server's furthest day and the finishes still
  waiting to be sent, so it moves on without signal.
- A workout is the program's when it was started from the routine that is due, from any page. Its finish names the day
  (`program` in `PUT /api/workouts/{id}`), saved with it: sent twice, it counts once. A program deleted meanwhile
  doesn't stop the workout from being saved. Any other workout leaves the program where it is.
- Progression is the next weight above: a program has no rule of its own.
- One is followed at a time. Starting begins at week 1; stopping, deleting or finishing it keeps the workouts. Deleting
  the last workout of a program takes it one step back.
- Changing the days or weeks of the one followed keeps its place: the next day is the first one after the last done.

### Volume and units
Volume = Σ weight × reps over non-warm-up sets. Weighted bodyweight adds the bodyweight; assisted subtracts it. The
bodyweight of a workout is the last weigh-in on or before its day (else the first one ever), so a new weigh-in
doesn't rewrite past volumes and records. The stored `volume_g` leaves the bodyweight out and reads add it, so a new
or deleted weigh-in changes nothing stored. Only the owner sees it counted: anyone else would read the bodyweight off
volume ÷ reps, so friends and public links get the added weights and no bodyweight e1RM. Everything is grams on the server. kg and lb both ship in v1, picked per account: lb shows rounded to
0.5 lb, typing 225 lb stores 102 058 g, and plate sets and bar weight exist in both units (45 lb bar,
45/35/25/10/5/2.5 lb plates).

### Import Hevy / Strong
Hevy CSV: `title, start_time, end_time, description, exercise_title, superset_id, exercise_notes, set_index, set_type,
weight_kg (or weight_lbs), reps, distance_km (or distance_miles), duration_seconds, rpe`. Strong CSV (`,` or `;`):
`Date, Workout Name, Duration, Exercise Name, Set Order (W/D/F or a number; rest timers and notes skipped), Weight,
Reps, Distance, Seconds, Notes, Workout Notes, RPE`; a bare `Weight` is in no stated unit, so the import screen asks kg
or lb (your account's first), and a bare `Distance` reads as km or miles with it. Local times read in the phone's time
zone. Names match, in order: the exercise picked last import, the same name, the same words however spaced ("Pull
Up", "Pullups"), then the most alike words (weighted Jaccard ≥ 0.6: the trailing `(Barbell)` read as a word,
plurals and punctuation dropped, a ` - Medium Grip` qualifier optional, a shared equipment word counting half and a
different one in full, "machine" always half). You confirm or pick; unmatched ones become custom exercises, their tracking guessed from the
values their sets have. Sets are fitted to the target's tracking and the app's limits. Re-importing skips workouts
already there (same start minute). Imported workouts are private, so years of history don't land in friends' feeds.

### Exercise dataset
`yuhonas/free-exercise-db`: about 800 exercises with muscles, equipment, instructions and photos, released as public
domain (check before shipping). The JSON is embedded and upserted by slug on start, so updates land with a release.
Photos are too heavy to embed (tens of MB): a `kipitfit fetch-images` command downloads them into the data volume, and
the app shows a muscle icon without them.

## Build order

One PR stack per phase.

1. **kipitidy 0.2.0** — shared components moved into the kit and released. Done.
2. **Skeleton from kipitiny** — config, ids, sqlitedb, store pattern, auth (sessions, fail limiter), api middleware
   and the embed. Invite-only accounts and admin invites. React shell with kipitidy, i18n en/fr with the missing-key
   tests, login, tab bar. Docker image, CI, release workflow. *Done, minus passkeys and mail. 0.2.0 runs on the
   homelab (ops repo: namespace, Deployment, Service, Ingress, longhorn PVC, ArgoCD Application, the namespace in the
   Velero schedule).*
3. **Exercise library** — seed loader, search and filters, custom exercises, exercise page without stats. *Done.*
4. **Routines and the live workout** — folders, routine editor, live workout store on the device, set types,
   supersets, rest timer in the foreground, finish and save. This is the core: it gets the most testing on a real
   iPhone. *Built; still to test on an iPhone. Records and e1RM wait for P5; with no service worker yet (P8) the app
   itself needs signal to open, though a running workout and its finish don't.*

   **Then exercise media**, before P5 — media bucket and `/api/media`, `pack import` with the `repdb-free` adapter
   (the pack replaces the library), pictures in the list, picker, live workout and exercise page. *Built; the homelab
   bucket waits for the cluster RustFS.*
5. **History, records, progress** — workout history and edit, records with live detection, exercise charts, weekly
   stats, calendar, sets per muscle. *Done.*
6. **Friends and feed** — friend requests, visibility, feed, kudos, comments, public workout link with OG card.
   *Built: friends by profile link or ID (kipitrek's flow), open sign-up when the hoster sets
   `KIPITFIT_REGISTRATION_ENABLED`, a feed of friends only, a public workout opening signed out with a server-drawn
   PNG card. The card's date is UTC: the server doesn't know the owner's time zone.*
7. **Import, measurements, tools** — Hevy and Strong CSV import with matching, export, body measurements, plate
   calculator, warm-up ramp, e1RM calculator. *Body measurements built, with the bodyweight in volume and records.
   Tools built, each where it is used and with no page of their own: the plate calculator and its warm-up ramp
   (45/70/88 % rounded to four of the smallest plate) in the live workout, the weights for 1 to 10 reps on an
   exercise's records. Import built: Hevy and Strong CSV, a stateless preview, the
   picks kept for the next import, imported workouts private. Export built: a Hevy CSV and a JSON of everything.*
8. **PWA polish** — Web Push for rest timer, kudos and comments; wake lock; offline app shell; install prompt.
   *Offline built: once opened, the app opens with no signal, shows the routines and data it last saw, and trains;
   the screen stays on during a workout. Install built: a card on Me until the app is installed, the browser's
   prompt where there is one, Share › Add to Home Screen on iPhone. Push built for kudos, comments and friend
   requests: a switch per device and one per kind on Me. The rest timer rings through a push while the app is in the
   background.*
9. **v1 gaps** — what the v1 list has that no phase covered: save a workout (yours or a friend's) as a routine,
   delete your account, admins who can make others admin. French exercise names wait (phase 11). *Workout to routine built: a
   friend's custom exercises become yours. Admins built: a Members list on Me with Make admin. Delete account built: with the password, refused for the only admin while others remain.*
10. **Account security** — sessions list, passkeys, mail. *Sessions list built: Me lists your signed-in browsers (last
   used, written at most every 5 minutes) to sign one out, or all but this one. Passkeys built: added on Me with the
   password (discoverable, user verified), "Use a passkey" on sign-in, without an email; go-webauthn behind the
   `PasskeyVerifier` port, ceremonies kept in memory for 5 minutes. Mail built: with `KIPITFIT_SMTP_*`, invites are
   emailed (the link still shows) and "Forgot password?" mails a one-hour reset link that signs out every session;
   without, nothing changes. Then kipitfit's own account code gave way to kipitid's shared accounts module and its
   pages (kipitid#74): authenticator apps, recovery codes, bans, the audit log and sign-up email checks came with it.*
11. **French exercise names** — a `name_fr` column, reviewed French names for the built-in library, shown and
   searched in French. A pack (RepDB ships no French) borrows the built-in French name of the exercise with the same
   English name; the others stay English.

## UI kit

kipitfit starts on `@kipit-labs/kipitidy` 0.2.0, which took in kipitrek's chart, avatar, popover, command, slider,
toggle and input-group, and kipitiny's EmptyState, StatCard, ConfirmDialog, Loading, Section, CopyField and friends.
Components only kipitfit needs stay in the app because of their fitness wording: set table row, rest timer bar, plate
visual, superset bracket, set-type badge.
