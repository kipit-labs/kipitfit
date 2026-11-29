import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "next-themes";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, Navigate, RouterProvider } from "react-router";
import { toast } from "sonner";
import { Toaster } from "@kipit-labs/kipitidy/sonner";
import { TooltipProvider } from "@kipit-labs/kipitidy/tooltip";

import "./index.css";
import i18n from "./i18n";
import { App, Home, Social } from "./App";
import { ApiError } from "./lib/api";
import { errorMessage } from "./lib/errors";
import { ExerciseDetail } from "./features/exercises/ExerciseDetail";
import { Exercises } from "./features/exercises/Exercises";
import { History, WorkoutDetail } from "./features/history/History";
import { Me } from "./features/me/Me";
import { Friends } from "./features/friends/Friends";
import { Profile } from "./features/friends/Profile";
import { Live } from "./features/live/Live";
import { Import } from "./features/import/Import";
import { Measurements } from "./features/measurements/Measurements";
import { Feed } from "./features/feed/Feed";
import { Progress } from "./features/progress/Progress";
import { ToolsPage } from "./features/tools/ToolsPage";
import { RoutineEditor } from "./features/routines/RoutineEditor";
import { Workout } from "./features/workout/Workout";

// A 401 anywhere means the session is gone: re-check auth to show the login.
const onError = (err: Error) => {
  if (err instanceof ApiError && err.status === 401) void queryClient.invalidateQueries({ queryKey: ["auth"] });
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
      { path: "feed", element: <Feed /> },
      { path: "workout", element: <Workout /> },
      { path: "live", element: <Live /> },
      { path: "routines/new", element: <RoutineEditor /> },
      { path: "routines/:id", element: <RoutineEditor /> },
      { path: "exercises", element: <Exercises /> },
      { path: "exercises/:id", element: <ExerciseDetail /> },
      { path: "history", element: <History /> },
      { path: "workouts/:id", element: <WorkoutDetail /> },
      { path: "progress", element: <Progress /> },
      { path: "measurements", element: <Measurements /> },
      { path: "tools", element: <ToolsPage /> },
      { path: "me", element: <Me /> },
      { path: "import", element: <Import /> },
      { path: "friends", element: <Friends /> },
      { path: "users/:id", element: <Profile /> },
      // App renders the invite and sign-up pages itself.
      { path: "invite", element: null },
      { path: "register", element: null },
      { path: "*", element: <Navigate to="/" replace /> },
    ],
  },
]);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <QueryClientProvider client={queryClient}>
        <TooltipProvider>
          <RouterProvider router={router} />
          {/* Top on phones too: the bottom holds the tabs and, during a workout, the rest timer. */}
          <Toaster position="top-center" />
        </TooltipProvider>
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>,
);

// The service worker keeps the app and its last data for when there's no signal (public/sw.js). Not in `pnpm dev`,
// where it would serve stale modules.
// Offline, its update check fails: the installed one goes on.
if (import.meta.env.PROD && "serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});
