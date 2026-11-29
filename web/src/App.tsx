import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, useLocation, useNavigate } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { SocialProvider } from "@kipit-labs/social";

import { isLanguage, setLanguage } from "@/i18n";
import { api, socialFetcher } from "@/lib/api";
import { authQuery } from "@/lib/auth";

import { AcceptInvite, ForgotPassword, Login, Register, ResetPassword, Setup } from "./features/auth/Auth";
import { LinkAccount } from "./features/auth/LinkAccount";
import { Layout } from "./features/layout/Layout";
import { PublicLayout } from "./features/layout/PublicLayout";

/** Pages a shared link opens without an account: a public workout, a public profile. */
const publicPage = /^\/(workouts|users)\/[^/]+$/;

/** Where "/" leads: the page a shared link opened before signing in, else the Workout tab. */
export function Home() {
  // Router state, never the URL: a link can't send someone off the site.
  const from = (useLocation().state as { from?: string } | null)?.from;
  return <Navigate to={from ?? "/workout"} replace />;
}

/** The shared friends, kudos and comments UI, on kipitfit's routes and session. */
export function Social({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const viewerId = useQuery(authQuery).data?.user?.id;
  // Connected to kipitid, people of its world may be friends here before they sign in: they show so.
  const notJoined = useQuery({ queryKey: ["notJoined"], queryFn: api.notJoined, enabled: !!viewerId }).data;
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const qc = useQueryClient();
  return (
    <SocialProvider
      apiBase="/api/social"
      appName="kipitfit"
      href={(person) => `/users/${person.id}`}
      viewerId={viewerId}
      signInHref="/"
      // Signing in at "/" comes back to this page (Home).
      navigate={(to) => navigate(to, to === "/" ? { state: { from: pathname } } : undefined)}
      onChange={(change) => {
        // The feed and profiles list workouts with their counts; friendships decide which.
        void qc.invalidateQueries({ queryKey: ["feed"] });
        void qc.invalidateQueries({ queryKey: ["users"] });
        if (change.type === "friend") void qc.invalidateQueries({ queryKey: ["notJoined"] });
        if (change.type !== "friend") void qc.invalidateQueries({ queryKey: ["workouts", change.path.split("/").pop()] });
      }}
      fetcher={socialFetcher}
      displayName={(person) => {
        const name = person.name || t("friends.noName");
        return notJoined?.includes(person.id) ? t("friends.notJoined", { name }) : name;
      }}
    >
      {children}
    </SocialProvider>
  );
}

/** Shows the sign-in screen the auth state calls for, else the app. */
export function App() {
  const { t } = useTranslation();
  const auth = useQuery(authQuery);
  const { pathname } = useLocation();
  const language = auth.data?.user?.language;
  // The account's language follows the user across devices.
  useEffect(() => {
    if (isLanguage(language)) setLanguage(language);
  }, [language]);

  if (auth.isPending) return <Loading className="min-h-svh items-center" />;
  if (auth.isError)
    return (
      <div className="flex min-h-svh flex-col items-center justify-center gap-4 p-4 text-center">
        <p>{t("errors.network")}</p>
        <Button variant="outline" onClick={() => auth.refetch()}>
          {t("common.retry")}
        </Button>
      </div>
    );
  const { setupRequired, registrationOpen, mail, user } = auth.data;
  // An emailed link works signed in too: it may be another account's, or the person's on a shared device.
  if (pathname === "/reset") return <ResetPassword />;
  if (!user) {
    if (pathname === "/invite") return <AcceptInvite />;
    if (pathname === "/link-account") return <LinkAccount />;
    if (pathname === "/forgot" && mail) return <ForgotPassword />;
    if (pathname === "/register" && registrationOpen) return <Register />;
    if (publicPage.test(pathname) && !setupRequired) return <PublicLayout />;
    return setupRequired ? <Setup /> : <Login />;
  }
  if (pathname === "/invite" || pathname === "/register" || pathname === "/forgot" || pathname === "/link-account") return <Navigate to="/" replace />;
  return <Layout />;
}
