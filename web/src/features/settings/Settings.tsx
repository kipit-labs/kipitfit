import { useQuery } from "@tanstack/react-query";
import { FileUp, LogOut, ShieldCheck, UserRound } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import {
  Agents,
  AtProvider,
  DeleteAccount,
  EmailSection,
  PasswordSection,
  ProfileSection,
  SecondFactors,
  Sessions,
  Setting,
  useAtProvider,
  useErrorToast,
  useSignOut,
  useUpdateMe,
} from "@kipit-labs/accounts";
import { Button } from "@kipit-labs/kipitidy/button";
import { InstallCard } from "@kipit-labs/kipitidy/install-card";
import { LinkCard } from "@kipit-labs/kipitidy/link-card";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { Section } from "@kipit-labs/kipitidy/section";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";
import { VisibilityPicker } from "@kipit-labs/social";

import { api, isAdmin, type User } from "@/lib/api";
import { authQuery, useMe } from "@/lib/auth";

import { Notifications } from "@/features/settings/Notifications";

const sections = ["profile", "notifications", "security", "data", "danger"] as const;

/** The account's settings, in sections: listed on the side from md, one after the other on phones. */
export function Settings() {
  const { t } = useTranslation();
  const me = useMe();
  const logout = useSignOut(useErrorToast()());
  const auth = useQuery(authQuery).data;
  // kipitid holds the profile and the ways to sign in of the accounts signing in there: they're edited on its account page.
  const atProvider = useAtProvider();
  const account = atProvider ? auth?.account : undefined;
  return (
    <>
      <PageHeader title={t("nav.settings")} className="mb-6" />
      <div className="md:grid md:grid-cols-[10rem_minmax(0,1fr)] md:gap-8">
        <nav aria-label={t("settings.sections")} className="hidden md:block">
          <ul className="sticky top-6 space-y-0.5">
            {sections.map((id) => (
              <li key={id}>
                <a
                  href={`#${id}`}
                  className="block rounded-md px-2 py-1.5 text-sm text-muted-foreground outline-none transition-colors hover:bg-muted hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50"
                >
                  {t(`settings.${id}`)}
                </a>
              </li>
            ))}
          </ul>
        </nav>
        <div className="max-w-2xl min-w-0 space-y-4 md:space-y-8">
          <Group id="profile">
            {account ? (
              <LinkCard
                href={account}
                icon={UserRound}
                heading={t("me.account")}
                description={t("me.accountDescription", { provider: new URL(account).host })}
              />
            ) : (
              <ProfileSection>
                <Training />
              </ProfileSection>
            )}
            <InstallCard
              title={t("install.title")}
              description={t("install.description")}
              iosDescription={t("install.ios")}
              installLabel={t("install.install")}
              failedLabel={t("errors.generic")}
            />
          </Group>
          <Group id="notifications">
            <Notifications me={me} />
          </Group>
          <Group id="security">
            {!auth?.localOff && !atProvider && <EmailSection />}
            {!auth?.passwordsOff && !auth?.localOff && !atProvider && <PasswordSection />}
            {atProvider ? <AtProvider /> : <SecondFactors />}
            <Sessions />
            <Agents />
            <Button variant="outline" className="w-full" loading={logout.isPending} onClick={() => logout.mutate()}>
              <LogOut data-icon="inline-start" />
              {t("me.signOut")}
            </Button>
          </Group>
          <Group id="data">
            <LinkCard asChild icon={FileUp} heading={t("import.title")} description={t("import.description")}>
              <Link to="/import" />
            </LinkCard>
            {/* The sidebar has it from md. */}
            {isAdmin(me) && (
              <LinkCard asChild icon={ShieldCheck} heading={t("nav.admin")} description={t("admin.description")} className="md:hidden">
                <Link to="/admin" />
              </LinkCard>
            )}
            <About />
          </Group>
          <Group id="danger">
            <DeleteAccount />
          </Group>
        </div>
      </div>
    </>
  );
}

/** One section of the settings, the side list's anchor; named for screen readers, its cards carry the titles. */
function Group({ id, children }: { id: (typeof sections)[number]; children: React.ReactNode }) {
  const { t } = useTranslation();
  return (
    <section id={id} aria-label={t(`settings.${id}`)} className="scroll-mt-6 space-y-4">
      {children}
    </section>
  );
}

/** kipitfit's own settings, under the name and language. */
function Training() {
  const { t } = useTranslation();
  const me = useMe();
  const toastError = useErrorToast();
  const update = useUpdateMe<User>(toastError(t("me.saveFailed")));
  return (
    <>
      <Setting label={t("me.unit")}>
        <Segmented value={me.unit} onValueChange={(v) => update.mutate({ unit: v as User["unit"] })}>
          <SegmentedItem value="kg">kg</SegmentedItem>
          <SegmentedItem value="lb">lb</SegmentedItem>
        </Segmented>
      </Setting>
      <VisibilityPicker legend={t("me.visibility")} of="profile" value={me.visibility} onChange={(visibility) => update.mutate({ visibility })} />
    </>
  );
}

/** The credit the exercise pack's licence asks for; nothing for the built-in library. */
function About() {
  const { t } = useTranslation();
  const lib = useQuery({ queryKey: ["library"], queryFn: api.library, staleTime: Infinity });
  const pack = lib.data?.pack;
  if (!pack?.credit) return null;
  return (
    <Section title={t("me.about")}>
      <a href={pack.creditUrl} target="_blank" rel="noopener" className="text-sm underline underline-offset-4">
        {pack.credit}
      </a>
    </Section>
  );
}
