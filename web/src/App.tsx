import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, useLocation } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { Loading } from "@kipit-labs/kipitidy/loading";

import { isLanguage, setLanguage } from "@/i18n";
import { authQuery } from "@/lib/auth";

import { AcceptInvite, ForgotPassword, Login, Register, ResetPassword, Setup } from "./features/auth/Auth";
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
    if (pathname === "/forgot" && mail) return <ForgotPassword />;
    if (pathname === "/register" && registrationOpen) return <Register />;
    if (publicPage.test(pathname) && !setupRequired) return <PublicLayout />;
    return setupRequired ? <Setup /> : <Login />;
  }
  if (pathname === "/invite" || pathname === "/register" || pathname === "/forgot") return <Navigate to="/" replace />;
  return <Layout />;
}
