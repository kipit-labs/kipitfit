import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronRight, FileUp, LogOut, ShieldCheck, Smartphone } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { LinkCard } from "@kipit-labs/kipitidy/link-card";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { Section } from "@kipit-labs/kipitidy/section";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";
import { VisibilityPicker } from "@kipit-labs/social";

import { currentLanguage, isLanguage, setLanguage } from "@/i18n";
import { api, type AuthState, type User } from "@/lib/api";
import { authQuery, useMe } from "@/lib/auth";
import { install, useInstall } from "@/lib/install";

import { DeleteAccount } from "@/features/settings/DeleteAccount";
import { Notifications } from "@/features/settings/Notifications";
import { Passkeys } from "@/features/settings/Passkeys";
import { Sessions } from "@/features/settings/Sessions";

const sections = ["profile", "notifications", "security", "data", "danger"] as const;

/** The account's settings, in sections: listed on the side from md, one after the other on phones. */
export function Settings() {
  const { t } = useTranslation();
  const me = useMe();
  const qc = useQueryClient();
  // Signed in at the provider, signing out goes on there, so its session ends too.
  const logout = useMutation({
    mutationFn: api.logout,
    onSuccess: (out) => (out?.redirect ? window.location.assign(out.redirect) : qc.resetQueries()),
  });
  const auth = useQuery(authQuery).data;
  const passkeys = auth?.passkeys;
  // An account the provider made keeps its passkeys there, and confirms its deletion by signing in there again.
  const provider = me.subject ? auth?.oidc : undefined;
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
            <Profile me={me} />
            <InstallCard />
          </Group>
          <Group id="notifications">
            <Notifications me={me} />
          </Group>
          <Group id="security">
            {provider ? <PasskeysAtProvider issuer={provider} /> : passkeys && <Passkeys />}
            <Sessions />
            <Button variant="outline" className="w-full" loading={logout.isPending} onClick={() => logout.mutate()}>
              <LogOut data-icon="inline-start" />
              {t("me.signOut")}
            </Button>
          </Group>
          <Group id="data">
            <Card to="/import" icon={FileUp} title={t("import.title")} description={t("import.description")} />
            {/* The sidebar has it from md. */}
            {me.isAdmin && (
              <Card to="/admin" icon={ShieldCheck} title={t("nav.admin")} description={t("admin.description")} className="md:hidden" />
            )}
            <About />
          </Group>
          <Group id="danger">
            <DeleteAccount provider={provider} />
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

function Card({ to, icon: Icon, title, description, className }: { to: string; icon: typeof FileUp; title: string; description: string; className?: string }) {
  return (
    <LinkCard asChild className={className}>
      <Link to={to}>
        <Icon className="size-5 shrink-0 text-muted-foreground" aria-hidden />
        <span className="min-w-0 flex-1">
          <span className="block font-medium">{title}</span>
          <span className="block text-muted-foreground">{description}</span>
        </span>
        <ChevronRight className="size-4 shrink-0 text-muted-foreground" aria-hidden />
      </Link>
    </LinkCard>
  );
}

function PasskeysAtProvider({ issuer }: { issuer: string }) {
  const { t } = useTranslation();
  return (
    <Section title={t("me.passkeys.title")}>
      <a href={issuer} className="text-sm underline underline-offset-4">
        {t("me.passkeys.atProvider", { provider: new URL(issuer).host })}
      </a>
    </Section>
  );
}

function Profile({ me }: { me: User }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [name, setName] = useState(me.name);
  const update = useMutation({
    meta: { error: t("me.saveFailed") },
    mutationFn: api.updateMe,
    onSuccess: (user) => {
      qc.setQueryData(authQuery.queryKey, (old?: AuthState) => ({ registrationOpen: false, ...old, setupRequired: false, user }));
      if (isLanguage(user.language)) setLanguage(user.language);
    },
  });
  const saveName = () => name.trim() !== me.name && update.mutate({ name });
  return (
    <Section title={t("me.profile")} description={me.email}>
      <FloatingInput
        label={t("auth.name")}
        autoComplete="name"
        value={name}
        onChange={(e) => setName(e.target.value)}
        onBlur={saveName}
        onKeyDown={(e) => e.key === "Enter" && saveName()}
      />
      <Setting label={t("me.language")}>
        <Segmented value={me.language || currentLanguage()} onValueChange={(v) => update.mutate({ language: v as User["language"] })}>
          <SegmentedItem value="en">English</SegmentedItem>
          <SegmentedItem value="fr">Français</SegmentedItem>
        </Segmented>
      </Setting>
      <Setting label={t("me.unit")}>
        <Segmented value={me.unit} onValueChange={(v) => update.mutate({ unit: v as User["unit"] })}>
          <SegmentedItem value="kg">kg</SegmentedItem>
          <SegmentedItem value="lb">lb</SegmentedItem>
        </Segmented>
      </Setting>
      <VisibilityPicker legend={t("me.visibility")} of="profile" value={me.visibility} onChange={(visibility) => update.mutate({ visibility })} />
    </Section>
  );
}

/** Until the app is installed: the browser's prompt, or on iPhone how to add it by hand. */
function InstallCard() {
  const { t } = useTranslation();
  const how = useInstall();
  if (how === "installed" || how === "none") return null;
  return (
    <section aria-labelledby="install-title" className="flex items-center gap-3 rounded-xl border bg-card p-4">
      <Smartphone className="size-5 shrink-0 text-muted-foreground" aria-hidden />
      <div className="min-w-0 flex-1">
        <h2 id="install-title" className="font-medium">
          {t("install.title")}
        </h2>
        <p className="text-sm text-muted-foreground">{t(how === "ios" ? "install.ios" : "install.description")}</p>
      </div>
      {how === "prompt" && (
        <Button size="sm" onClick={() => void install()}>
          {t("install.install")}
        </Button>
      )}
    </section>
  );
}

function Setting({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-4">
      <span className="text-sm font-medium">{label}</span>
      {children}
    </div>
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
