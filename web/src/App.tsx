import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, useLocation, useNavigate } from "react-router";
import {
  AcceptInvite,
  AccountsProvider,
  ConfirmEmail,
  ConnectAgent,
  ForgotPassword,
  LinkAccount,
  NewRecoveryCodes,
  Register,
  ResetPassword,
  SecondStep,
  Setup,
  SignIn,
  VerifyEmail,
} from "@kipit-labs/accounts";
import { Button } from "@kipit-labs/kipitidy/button";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { SocialProvider } from "@kipit-labs/social";

import { isLanguage, setLanguage } from "@/i18n";
import { socialFetcher } from "@/lib/api";
import { authQuery, movedLink, signedOutPaths } from "@/lib/auth";

import { Layout } from "./features/layout/Layout";
import { AccountsLayout } from "./features/layout/Page";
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
  const viewerId = useQuery(authQuery).data?.user?.id;
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const qc = useQueryClient();
  return (
    <SocialProvider
      apiBase="/api/social"
      appName="kipitfit"
      href={(person) => `/users/${person.id}`}
      viewerId={viewerId}
      signInHref="/login"
      // Signing in there comes back to this page (Home).
      navigate={(to) => navigate(to, to === "/login" ? { state: { from: pathname } } : undefined)}
      onChange={(change) => {
        // The feed and profiles list workouts with their counts; friendships and blocks decide which.
        void qc.invalidateQueries({ queryKey: ["feed"] });
        void qc.invalidateQueries({ queryKey: ["users"] });
        // A block hides the person's kudos and comments on any workout.
        if (change.type === "block") void qc.invalidateQueries({ queryKey: ["workouts"] });
        if ("path" in change) void qc.invalidateQueries({ queryKey: ["workouts", change.path.split("/").pop()] });
      }}
      fetcher={socialFetcher}
    >
      {children}
    </SocialProvider>
  );
}

/** Where an account's picture is: kipitid's, served by kipitfit (usePicture's address, outside the SocialProvider). */
const picture = (u: { id: string; picture?: string }) => u.picture && `/api/social/people/${u.id}/picture?v=${encodeURIComponent(u.picture)}`;

const onLanguage = (lng: string) => isLanguage(lng) && setLanguage(lng);

/** The accounts package's pages on kipitfit's router and requests; connected, kipitid is the home provider. */
export function App() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const auth = useQuery(authQuery).data;
  const home = auth?.oidc ? { name: new URL(auth.oidc).host, start: "/api/auth/oidc/start", account: auth.account } : undefined;
  return (
    <AccountsProvider
      appName="kipitfit"
      navigate={(href, options) => void navigate(href, options)}
      fetcher={socialFetcher}
      home={home}
      providers={false}
      usernames={false}
      picture={picture}
      // Not "/", the server's home page for the signed out: reloading would leave the sign-in.
      paths={{ signIn: "/login", audit: (email) => `/admin/audit?${new URLSearchParams(email ? { email } : {})}` }}
      agentScopes={{ read: t("agents.read"), write: t("agents.write") }}
      onLanguage={onLanguage}
      page={AccountsLayout}
    >
      <Screen />
      <NewRecoveryCodes />
    </AccountsProvider>
  );
}

/** Shows the sign-in screen the auth state calls for, else the app. */
function Screen() {
  const { t } = useTranslation();
  const auth = useQuery(authQuery);
  const { pathname, search, state } = useLocation();
  const language = auth.data?.user?.language;
  // The account's language follows the user across devices.
  useEffect(() => {
    if (isLanguage(language)) setLanguage(language);
  }, [language]);
  // Signed in, the layout names the tab; a public page names itself. Else the last page's name goes, at sign-out too.
  usePageTitle(auth.data?.user || publicPage.test(pathname) ? undefined : "");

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
  const { setupRequired, registrationOpen, mfa, user } = auth.data;
  const moved = movedLink(pathname, search);
  if (moved) return <Navigate to={moved} replace />;
  // An emailed link works signed in too: it may be another account's, or the person's on a shared device.
  if (pathname === "/reset-password") return <ResetPassword />;
  if (pathname === "/verify-email") return <VerifyEmail />;
  if (pathname === "/confirm-email") return <ConfirmEmail />;
  if (pathname === "/invite") return <AcceptInvite />;
  if (!user) {
    if (setupRequired) return <Setup />;
    if (mfa?.length) return <SecondStep methods={mfa} />;
    if (pathname === "/link-account") return <LinkAccount />;
    if (pathname === "/forgot-password") return <ForgotPassword />;
    if (pathname === "/register" && registrationOpen) return <Register />;
    if (publicPage.test(pathname)) return <PublicLayout />;
    return <SignIn />;
  }
  // Signed out, an AI agent's request waits on this same page behind the sign-in.
  if (pathname === "/connect-agent") return <ConnectAgent />;
  if (signedOutPaths.includes(pathname)) return <Navigate to="/" state={state} replace />;
  return <Layout />;
}
