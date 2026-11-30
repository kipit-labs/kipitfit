import type { LoggedSet, WorkoutBody } from "@/features/live/model";
import { createPasskey, getPasskey, type CreationOptionsJSON, type RequestOptionsJSON } from "@/lib/webauthn";

export class ApiError extends Error {
  readonly status: number;
  /** Names the error for the UI, which shows errors.<code> in its language. */
  readonly code?: string;
  /** Values the message for code is built from, e.g. a length limit. */
  readonly params?: Record<string, string | number>;

  constructor(status: number, message: string, code?: string, params?: Record<string, string | number>) {
    super(message);
    this.status = status;
    this.code = code;
    this.params = params;
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !(init.body instanceof FormData)) headers.set("Content-Type", "application/json");
  const res = await fetch(`/api${path}`, { ...init, headers, credentials: "same-origin" });
  if (!res.ok) {
    let body: { error?: string; code?: string; params?: Record<string, string | number> } = {};
    try {
      body = await res.json();
    } catch {
      // Non-JSON error body.
    }
    throw new ApiError(res.status, body.error ?? res.statusText, body.code, body.params);
  }
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

/** The social package's requests, made by request so they throw ApiError: url is the full path, /api included. */
export const socialFetcher = <T>(url: string, init: RequestInit) => request<T>(url.replace(/^\/api/, ""), init);

const send = <T>(method: string, path: string, body?: unknown) =>
  request<T>(path, { method, body: body === undefined ? undefined : JSON.stringify(body) });

export type Unit = "kg" | "lb";

/** Who sees a user's workouts, or one workout's. */
export type Visibility = "private" | "friends" | "public";

/** What other users see of an account. */
export type Person = { id: string; name: string };

/** A bar's weight and the plate sizes on hand, in grams, heaviest first. */
export type Plates = { barG: number; platesG: number[] };

export type User = {
  id: string;
  email: string;
  /** Who the user is at the provider, for an account it made: their passkeys and password are there. */
  subject?: string;
  name: string;
  isAdmin: boolean;
  /** "" until the user picks one. */
  language: "" | "en" | "fr";
  unit: Unit;
  visibility: Visibility;
  /** null: the standard set of the unit. */
  plates: Plates | null;
  /** The notification kinds turned off; null for none. */
  pushMuted: PushKind[] | null;
  createdAt: string;
};

export type PushKind = "rest" | "kudos" | "comment" | "friend";

/** A browser that gets the user's notifications. */
export type PushDevice = { name: string; endpoint: string; createdAt: string };

/** registrationOpen: anyone may sign up (else only invites let people in). oidc names the provider to sign in at,
 * when there is one; localLogin is whether passwords sign in too. account is kipitid's account page, when the
 * provider is kipitid: the accounts it made edit their profile there. */
export type AuthState = {
  setupRequired: boolean;
  registrationOpen: boolean;
  passkeys?: boolean;
  mail?: boolean;
  oidc?: string;
  localLogin?: boolean;
  account?: string;
  user?: User;
};

/** A passkey that signs me in without a password. */
export type Passkey = { id: string; name: string; createdAt: string; lastUsedAt?: string };

type Prompt<T> = { ceremony: string; options: T };

/** An account as admins see it. */
export type Member = { id: string; name: string; email: string; isAdmin: boolean; createdAt: string };

/** One of my signed-in browsers. */
export type Session = { id: string; userAgent: string; createdAt: string; lastSeenAt?: string; current: boolean };

export type Invite = { id: string; email: string; createdBy: string; createdAt: string; expiresAt: string };

export type ExerciseKind =
  | "weight_reps"
  | "reps_only"
  | "weighted_bodyweight"
  | "assisted_bodyweight"
  | "duration"
  | "distance_duration";

/** An exercise as the list returns it. */
export type ExerciseSummary = {
  id: string;
  name: string;
  /** A library exercise's French name, when it has one: shown through exerciseName. */
  nameFr?: string;
  kind: ExerciseKind;
  category: string;
  equipment: string;
  primaryMuscles: string[];
  secondaryMuscles: string[];
  /** The user's own exercise, which they can change; the rest is the shared library. */
  custom: boolean;
  /** Deleted while a routine or workout used it: hidden from the library, kept where it's used. */
  archived: boolean;
  /** Bucket keys of a pack exercise's frames (start, peak), served under /api/media; missing in older saved workouts. */
  media?: string[];
};

/** Where the exercise library came from, and the credit its licence asks for. */
export type Library = {
  pack: { name: string; version: string; credit: string; creditUrl: string } | null;
  media: boolean;
};

export type Exercise = ExerciseSummary & { level?: string; force?: string; mechanic?: string; instructions?: string[] };

export type ExerciseInput = Partial<
  Pick<Exercise, "name" | "kind" | "category" | "equipment" | "primaryMuscles" | "secondaryMuscles">
>;

export type SetType = "normal" | "warmup" | "drop" | "failure";

/** A target set of a routine; each target is null when not set. */
export type RoutineSet = {
  type: SetType;
  weightG?: number | null;
  repsMin?: number | null;
  repsMax?: number | null;
  durationS?: number | null;
  distanceM?: number | null;
};

export type RoutineExercise = {
  exerciseId: string;
  /** Group letter shared by the exercises of a superset. */
  superset?: string;
  /** Rest after each set in seconds; null for the app default, 0 for none. */
  restS: number | null;
  notes: string;
  sets: RoutineSet[];
  /** Filled in by the server. */
  exercise?: ExerciseSummary;
};

export type Folder = { id: string; name: string };

export type Routine = {
  id: string;
  folderId?: string;
  name: string;
  notes: string;
  exercises: RoutineExercise[];
  /** When its latest workout ended; null if never done. */
  lastDoneAt?: string | null;
};

export type RoutineInput = Omit<Routine, "id" | "lastDoneAt">;

export type RecordKind =
  | "e1rm"
  | "weight"
  | "set_volume"
  | "session_volume"
  | "reps"
  | "session_reps"
  | "duration"
  | "distance";

/** A best that a workout beat: value is in grams, reps, seconds or metres, by kind. */
export type PersonalRecord = {
  exerciseId?: string;
  kind: RecordKind;
  value: number;
  /** The best it beat; missing for a current best. */
  previous?: number;
  workoutId: string;
  startedAt: string;
  /** Index of the exercise in the workout and of the set in it; set is -1 for a workout total. */
  exercise: number;
  set: number;
  weightG?: number;
  reps?: number;
  durationS?: number;
  distanceM?: number;
};

/** One workout's sets of an exercise, with its best of each record kind and the records it beat. */
export type ExerciseSession = {
  workoutId: string;
  title: string;
  startedAt: string;
  sets: LoggedSet[];
  best: Partial<Record<RecordKind, number>>;
  records: PersonalRecord[];
};

/** A saved workout, with the records it beat. */
export type LoggedWorkout = {
  id: string;
  title: string;
  notes: string;
  routineId?: string;
  startedAt: string;
  endedAt: string;
  volumeG: number;
  /** "" follows the owner's. */
  visibility: Visibility | "";
  /** Set when it's someone else's. */
  owner?: Person;
  kudos: number;
  comments: number;
  /** Whether the viewer gave kudos. */
  kudoed: boolean;
  exercises: { exerciseId: string; superset?: string; notes: string; exercise?: ExerciseSummary; sets: LoggedSet[] }[];
  records: PersonalRecord[];
};

export type MeasureKind =
  | "weight"
  | "body_fat"
  | "neck"
  | "chest"
  | "waist"
  | "hips"
  | "arm_l"
  | "arm_r"
  | "thigh_l"
  | "thigh_r"
  | "calf_l"
  | "calf_r";
/** value: grams for weight, tenths of a percent for body fat, millimetres for lengths. */
export type Measurement = { id: string; kind: MeasureKind; value: number; measuredAt: string };

export type WorkoutPage = { workouts: LoggedWorkout[]; next?: string };

const page = (after: string) => (after ? `?after=${encodeURIComponent(after)}` : "");

/** A workout in figures, for the Progress tab. */
export type WorkoutStats = {
  id: string;
  startedAt: string;
  endedAt: string;
  volumeG: number;
  sets: number;
  /** Working sets per primary muscle. */
  muscles: Record<string, number>;
};

export type ExerciseProgress = {
  records: PersonalRecord[];
  /** Heaviest weight lifted for at least reps reps, 1 to 12. */
  repRecords: { reps: number; weightG: number; workoutId: string; startedAt: string }[];
  /** Newest first. */
  sessions: ExerciseSession[];
};

/** What an import of a Hevy or Strong export would bring; exercise null: a new one of kind. */
export type ImportPreview = {
  source: "hevy" | "strong";
  workouts: number;
  /** Workouts not in the history yet: the rest are skipped. */
  new: number;
  exercises: { name: string; sets: number; exercise: ExerciseSummary | null; kind: ExerciseKind }[];
};

export type ImportResult = { imported: number; skipped: number; exercises: number };

/** An export to upload: weights it doesn't label are in unit, its times in the phone's zone. */
export type ImportFile = { file: File; unit: Unit };

const importForm = ({ file, unit }: ImportFile, mapping?: Record<string, string>) => {
  const form = new FormData();
  form.set("file", file);
  form.set("unit", unit);
  form.set("tz", Intl.DateTimeFormat().resolvedOptions().timeZone);
  if (mapping) form.set("mapping", JSON.stringify(mapping));
  return form;
};

export const api = {
  authState: () => request<AuthState>("/auth/state"),
  setup: (b: { setupToken: string; email: string; name: string; password: string }) => send<User>("POST", "/auth/setup", b),
  login: (b: { email: string; password: string }) => send<User>("POST", "/auth/login", b),
  register: (b: { email: string; name: string; password: string }) => send<User>("POST", "/auth/register", b),
  /** redirect: the provider's sign-out, to send the browser to, for a session signed in there. */
  logout: () => send<{ redirect: string } | undefined>("POST", "/auth/logout"),
  /** password is "" for an account the provider made: a fresh sign-in there confirms instead. */
  deleteMe: (password = "") => send<void>("DELETE", "/me", { password }),
  acceptInvite: (b: { token: string; name: string; password: string }) => send<User>("POST", "/invites/accept", b),
  updateMe: (b: Partial<Pick<User, "name" | "language" | "unit" | "visibility"> & { plates: Plates; pushMuted: PushKind[] }>) =>
    send<User>("PATCH", "/me", b),
  push: () => request<{ publicKey: string; devices: PushDevice[] }>("/push"),
  subscribePush: (name: string, sub: PushSubscriptionJSON) => send<void>("PUT", "/push/subscription", { name, ...sub }),
  unsubscribePush: (endpoint: string) => send<void>("DELETE", "/push/subscription", { endpoint }),
  // keepalive: sent as the app goes to the background, which may stop it right after.
  scheduleRest: (endsAt: number, endpoint: string) =>
    request<void>("/push/rest", { method: "PUT", keepalive: true, body: JSON.stringify({ endsAt: new Date(endsAt).toISOString(), endpoint }) }),
  cancelRest: () => request<void>("/push/rest", { method: "DELETE", keepalive: true }),
  invites: () => request<Invite[]>("/admin/invites"),
  createInvite: (email: string) => send<Invite & { link: string; emailed: boolean }>("POST", "/admin/invites", { email }),
  forgotPassword: (email: string) => send<void>("POST", "/auth/forgot", { email }),
  resetPassword: (b: { token: string; password: string }) => send<User>("POST", "/auth/reset", b),
  deleteInvite: (id: string) => send<void>("DELETE", `/admin/invites/${id}`),
  members: () => request<Member[]>("/admin/users"),
  /** The ids of my friends and requests not on kipitfit yet: people of kipitid who never signed in here. */
  notJoined: () => request<string[]>("/people/not-joined"),
  makeAdmin: (id: string) => send<void>("PUT", `/admin/users/${id}/admin`),
  passkeys: () => request<Passkey[]>("/passkeys"),
  /** Takes the password, then the browser's passkey prompt. */
  addPasskey: async (password: string, name: string) => {
    const { ceremony, options } = await send<Prompt<CreationOptionsJSON>>("POST", "/passkeys/begin", { password });
    return send<Passkey>("POST", "/passkeys", { ceremony, name, credential: await createPasskey(options) });
  },
  deletePasskey: (id: string) => send<void>("DELETE", `/passkeys/${id}`),
  /** The browser offers the passkeys it holds for the app: no email needed. */
  loginPasskey: async () => {
    const { ceremony, options } = await send<Prompt<RequestOptionsJSON>>("POST", "/auth/passkey/begin", {});
    return send<User>("POST", "/auth/passkey/finish", { ceremony, credential: await getPasskey(options) });
  },
  /** The email of the provider's sign-in waiting in this browser to be linked to its account here. */
  pendingLink: () => request<{ email: string; passkeys: boolean }>("/auth/oidc/link"),
  linkAccount: (password: string) => send<User>("POST", "/auth/oidc/link", { password }),
  linkPasskey: async () => {
    const { ceremony, options } = await send<Prompt<RequestOptionsJSON>>("POST", "/auth/oidc/link/passkey/begin", {});
    return send<User>("POST", "/auth/oidc/link/passkey", { ceremony, credential: await getPasskey(options) });
  },
  cancelLink: () => send<void>("DELETE", "/auth/oidc/link"),
  sessions: () => request<Session[]>("/sessions"),
  signOutSession: (id: string) => send<void>("DELETE", `/sessions/${id}`),
  signOutOthers: () => send<void>("DELETE", "/sessions"),
  exercises: () => request<ExerciseSummary[]>("/exercises"),
  library: () => request<Library>("/library"),
  exercise: (id: string) => request<Exercise>(`/exercises/${id}`),
  createExercise: (b: ExerciseInput) => send<Exercise>("POST", "/exercises", b),
  updateExercise: (id: string, b: ExerciseInput) => send<Exercise>("PATCH", `/exercises/${id}`, b),
  deleteExercise: (id: string) => send<void>("DELETE", `/exercises/${id}`),
  routines: () => request<{ folders: Folder[]; routines: Routine[] }>("/routines"),
  createRoutine: (b: RoutineInput) => send<Routine>("POST", "/routines", b),
  routineFromWorkout: (workoutId: string) => send<Routine>("POST", `/workouts/${workoutId}/routine`, {}),
  updateRoutine: (id: string, b: RoutineInput) => send<Routine>("PUT", `/routines/${id}`, b),
  deleteRoutine: (id: string) => send<void>("DELETE", `/routines/${id}`),
  reorder: (b: { folders?: string[]; routines?: string[] }) => send<void>("PUT", "/routines/order", b),
  createFolder: (name: string) => send<Folder>("POST", "/folders", { name }),
  renameFolder: (id: string, name: string) => send<Folder>("PATCH", `/folders/${id}`, { name }),
  deleteFolder: (id: string) => send<void>("DELETE", `/folders/${id}`),
  putWorkout: (id: string, b: WorkoutBody) => send<LoggedWorkout>("PUT", `/workouts/${id}`, b),
  workouts: (after = "") => request<WorkoutPage>(`/workouts${page(after)}`),
  workout: (id: string) => request<LoggedWorkout>(`/workouts/${id}`),
  deleteWorkout: (id: string) => send<void>("DELETE", `/workouts/${id}`),
  feed: (after = "") => request<WorkoutPage>(`/feed${page(after)}`),
  userWorkouts: (id: string, after = "") => request<WorkoutPage>(`/users/${encodeURIComponent(id)}/workouts${page(after)}`),
  measurements: () => request<Measurement[]>("/measurements"),
  addMeasurement: (m: Omit<Measurement, "id">) => send<Measurement>("POST", "/measurements", m),
  deleteMeasurement: (id: string) => send<void>("DELETE", `/measurements/${id}`),
  previewImport: (f: ImportFile) => request<ImportPreview>("/import/preview", { method: "POST", body: importForm(f) }),
  /** mapping: the names whose match was changed, to an exercise id or "" for a new exercise. */
  runImport: (f: ImportFile, mapping: Record<string, string>) =>
    request<ImportResult>("/import", { method: "POST", body: importForm(f, mapping) }),
  bests: (exerciseIds: string[]) =>
    request<Record<string, Partial<Record<RecordKind, number>>>>(`/bests?exercise=${exerciseIds.map(encodeURIComponent).join(",")}`),
  stats: (from: Date) => request<WorkoutStats[]>(`/stats?from=${encodeURIComponent(from.toISOString())}`),
  exerciseProgress: (id: string) => request<ExerciseProgress>(`/exercises/${id}/progress`),
  previous: (exerciseIds: string[]) =>
    // v=2: the service worker keeps answers by URL, and the one before held a flat list per exercise.
    request<Record<string, LoggedSet[][]>>(`/previous?v=2&exercise=${exerciseIds.map(encodeURIComponent).join(",")}`),
};
