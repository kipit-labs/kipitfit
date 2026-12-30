import { useQuery } from "@tanstack/react-query";
import { FileUp, LogOut, ShieldCheck } from "lucide-react";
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
import { AppVisibility, VisibilityPicker } from "@kipit-labs/social";

import { api, isAdmin, type User } from "@/lib/api";
import { authQuery, useMe } from "@/lib/auth";

import { PlatesSetting } from "@/features/plates/PlatesSetting";
import { Notifications, Toggle } from "@/features/settings/Notifications";

const sections = ["profile", "training", "notifications", "security", "data", "danger"] as const;

/** The account's settings, in sections: listed on the side from md, one after the other on phones. */
export function Settings() {
  const { t } = useTranslation();
  const me = useMe();
  const logout = useSignOut(useErrorToast()());
  const auth = useQuery(authQuery).data;
  // The ways to sign in of the accounts signing in at the provider are there.
  const atProvider = useAtProvider();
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
            {/* kipitid keeps the unit too, as it says there. */}
            <ProfileSection>
              {!auth?.atKipitid && <WeightUnit />}
              <WhoSees />
            </ProfileSection>
            <InstallCard
              title={t("install.title")}
              description={t("install.description")}
              iosDescription={t("install.ios")}
              installLabel={t("install.install")}
              failedLabel={t("errors.generic")}
            />
          </Group>
          <Group id="training">
            <SuggestedWeights />
            <PlatesSetting />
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

/** The unit weights show in, under the name and language. */
function WeightUnit() {
  const { t } = useTranslation();
  const me = useMe();
  const toastError = useErrorToast();
  const update = useUpdateMe<User>(toastError(t("me.saveFailed")));
  return (
    <Setting label={t("me.unit")}>
      <Segmented value={me.unit} onValueChange={(v) => update.mutate({ unit: v as User["unit"] })}>
        <SegmentedItem value="kg">kg</SegmentedItem>
        <SegmentedItem value="lb">lb</SegmentedItem>
      </Segmented>
    </Setting>
  );
}

/** Whether the live workout says what to lift next. */
function SuggestedWeights() {
  const { t } = useTranslation();
  const me = useMe();
  const toastError = useErrorToast();
  const update = useUpdateMe<User>(toastError(t("me.saveFailed")));
  return (
    <Section title={t("suggest.title")} description={t("suggest.description")}>
      <Toggle label={t("suggest.on")} checked={!me.suggestOff} disabled={update.isPending} onChange={(on) => update.mutate({ suggestOff: !on })} />
    </Section>
  );
}

/** Who sees the workouts: kipitfit's own choice or, once a sync brought kipitid's, that one. */
function WhoSees() {
  const { t } = useTranslation();
  const me = useMe();
  const toastError = useErrorToast();
  // null: the same as kipitid.
  const update = useUpdateMe<Omit<User, "visibility"> & { visibility: User["visibility"] | null }>(toastError(t("me.saveFailed")));
  const { atKipitid } = useQuery(authQuery).data ?? {};
  const save = (visibility: User["visibility"] | null) => update.mutate({ visibility });
  if (!atKipitid || !me.kipitidVisibility) return <VisibilityPicker legend={t("me.visibility")} of="profile" value={me.visibility} onChange={save} />;
  return (
    <fieldset>
      <legend className="mb-2 text-sm font-medium">{t("me.visibility")}</legend>
      <AppVisibility
        value={me.visibility}
        kipitid={me.kipitidVisibility}
        own={me.visibilityFrom !== "kipitid"}
        kept={me.visibilityFrom === "link"}
        onChange={save}
      />
    </fieldset>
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
