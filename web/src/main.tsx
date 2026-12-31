import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "next-themes";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, Navigate, RouterProvider } from "react-router";
import { toast } from "sonner";
import { noteStepUp } from "@kipit-labs/accounts";
import { setPageTitle } from "@kipit-labs/kipitidy/page-title";
import { Toaster } from "@kipit-labs/kipitidy/sonner";
import { TooltipProvider } from "@kipit-labs/kipitidy/tooltip";
import { listenForInstall } from "@kipit-labs/kipitidy/use-install";

import "./index.css";
import i18n from "./i18n";
import { App, Home, Social } from "./App";
import { ApiError } from "./lib/api";
import { errorMessage } from "./lib/errors";
import { ExerciseDetail } from "./features/exercises/ExerciseDetail";
import { Exercises } from "./features/exercises/Exercises";
import { History } from "./features/history/History";
import { WorkoutDetail } from "./features/history/WorkoutDetail";
import { AdminAudit, AdminLayout, AdminMembers } from "./features/admin/Admin";
import { Account } from "./features/settings/Account";
import { Notifications } from "./features/settings/Notifications";
import { Training } from "./features/settings/Training";
import { Friends } from "./features/friends/Friends";
import { Profile } from "./features/friends/Profile";
import { Live } from "./features/live/Live";
import { Import } from "./features/import/Import";
import { Measurements } from "./features/measurements/Measurements";
import { Feed } from "./features/feed/Feed";
import { Progress } from "./features/progress/Progress";
import { ProgramEditor } from "./features/programs/ProgramEditor";
import { Programs } from "./features/programs/Programs";
import { RoutineEditor } from "./features/routines/RoutineEditor";
import { Routines, Workout } from "./features/workout/Workout";
import type { PageHandle } from "./features/layout/Page";
import { Theme } from "./features/layout/Theme";

// From md, pages grow to max-w-6xl unless they say otherwise: forms and settings narrower, feeds and lists too. From
// lg some put a second column beside them, a rail or a side panel, and grow with it.
const form: PageHandle = { width: "max-w-2xl" };
const list: PageHandle = { width: "max-w-3xl" };
const formAndRail: PageHandle = { width: "max-w-2xl lg:max-w-5xl" };
const listAndRail: PageHandle = { width: "max-w-3xl lg:max-w-5xl" };
const wide: PageHandle = { width: "max-w-3xl lg:max-w-6xl" };

// A 401 anywhere means the session (or the sign-in waiting for its second step) is gone: re-check auth to show the
// sign-in. An admin action asking for a fresh second factor turns the admin pages to asking for one.
const onError = (err: Error) => {
  if (err instanceof ApiError && err.status === 401) void queryClient.invalidateQueries({ queryKey: ["auth"] });
  noteStepUp(queryClient, err);
};
declare module "@tanstack/react-query" {
  interface Register {
    // error: the toast title when the mutation fails. false when the caller shows the error itself.
    mutationMeta: { error?: string | false };
  }
}

const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({
    onError: (err, _vars, _ctx, mutation) => {
      onError(err);
      const title = mutation.meta?.error;
      if (title !== false) toast.error(title ?? i18n.t("errors.generic"), { description: errorMessage(err) });
    },
  }),
  defaultOptions: {
    queries: { retry: (n, err) => !(err instanceof ApiError && err.status < 500) && n < 2 },
  },
});

const router = createBrowserRouter([
  {
    path: "/",
    element: (
      <Social>
        <App />
      </Social>
    ),
    children: [
      { index: true, element: <Home /> },
      { path: "feed", element: <Feed />, handle: listAndRail },
      { path: "workout", element: <Workout />, handle: list },
      { path: "live", element: <Live />, handle: formAndRail },
      { path: "routines", element: <Routines />, handle: list },
      { path: "routines/new", element: <RoutineEditor />, handle: formAndRail },
      { path: "routines/:id", element: <RoutineEditor />, handle: formAndRail },
      { path: "programs", element: <Programs />, handle: list },
      { path: "programs/new", element: <ProgramEditor />, handle: formAndRail },
      { path: "programs/:id", element: <ProgramEditor />, handle: formAndRail },
      { path: "exercises", element: <Exercises />, handle: list },
      { path: "exercises/:id", element: <ExerciseDetail />, handle: wide },
      { path: "history", element: <History />, handle: listAndRail },
      { path: "workouts/:id", element: <WorkoutDetail />, handle: wide },
      { path: "progress", element: <Progress />, handle: wide },
      { path: "measurements", element: <Measurements />, handle: wide },
      { path: "settings", element: <Account />, handle: form },
      { path: "settings/training", element: <Training />, handle: form },
      { path: "settings/notifications", element: <Notifications />, handle: form },
      // Security was a page of its own, settings and admin one Me page.
      { path: "settings/security", element: <Navigate to="/settings" replace /> },
      { path: "me", element: <Navigate to="/settings" replace /> },
      {
        path: "admin",
        element: <AdminLayout />,
        children: [
          { index: true, element: <AdminMembers />, handle: wide },
          { path: "invites", element: <Navigate to="/admin" replace /> },
          { path: "audit", element: <AdminAudit />, handle: wide },
        ],
      },
      { path: "import", element: <Import />, handle: form },
      { path: "friends", element: <Friends />, handle: list },
      { path: "users/:id", element: <Profile />, handle: list },
      { path: "*", element: <Navigate to="/" replace /> },
    ],
  },
], { basename: import.meta.env.BASE_URL.replace(/\/$/, "") || undefined }); // the demo's is a folder

// The browser's install prompt can come before the Settings card mounts.
listenForInstall();

setPageTitle({ app: "kipitfit" });

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <QueryClientProvider client={queryClient}>
        <Theme />
        <TooltipProvider>
          <RouterProvider router={router} />
          {/* Top on phones too: the bottom holds the tabs and, during a workout, the rest timer. */}
          <Toaster position="top-center" mobilePosition="top-center" />
        </TooltipProvider>
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>,
);

// The service worker keeps the app and its last data for when there's no signal (public/sw.js). Not in `pnpm dev`,
// where it would serve stale modules.
// Offline, its update check fails: the installed one goes on. The demo has its own.
if (import.meta.env.PROD && import.meta.env.MODE !== "demo" && "serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});
