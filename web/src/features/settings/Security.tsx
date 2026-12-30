import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import {
  Agents,
  AtProvider,
  DeleteAccount,
  EmailSection,
  PasswordSection,
  SecondFactors,
  Sessions,
  useAtProvider,
} from "@kipit-labs/accounts";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";

import { authQuery } from "@/lib/auth";

/** How the account signs in, where it is signed in, and deleting it. */
export function Security() {
  const { t } = useTranslation();
  const auth = useQuery(authQuery).data;
  // The ways to sign in of the accounts signing in at the provider are there.
  const atProvider = useAtProvider();
  usePageTitle(t("settings.security"));
  return (
    <>
      <PageHeader title={t("settings.security")} back={<Link to="/settings">{t("nav.settings")}</Link>} className="mb-6" />
      <div className="space-y-4">
        {!auth?.localOff && !atProvider && <EmailSection />}
        {!auth?.passwordsOff && !auth?.localOff && !atProvider && <PasswordSection />}
        {atProvider ? <AtProvider /> : <SecondFactors />}
        <Sessions />
        <Agents />
        <DeleteAccount />
      </div>
    </>
  );
}
