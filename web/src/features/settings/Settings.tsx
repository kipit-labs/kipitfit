import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronRight, FileUp, LogOut, Smartphone, Trash2, Users } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Section } from "@kipit-labs/kipitidy/section";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";
import { useConnections, VisibilityPicker } from "@kipit-labs/social";

import { currentLanguage, isLanguage, setLanguage } from "@/i18n";
import { api, type AuthState, type User } from "@/lib/api";
import { authQuery, useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { install, useInstall } from "@/lib/install";

import { PageTitle } from "@/features/layout/Layout";
import { DeleteAccount } from "@/features/me/DeleteAccount";
import { Members } from "@/features/me/Members";
import { Notifications } from "@/features/me/Notifications";
import { Passkeys } from "@/features/me/Passkeys";
import { Sessions } from "@/features/me/Sessions";

export function Me() {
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
  // Local login off, people join at the provider: no invites here.
  const invites = me.isAdmin && auth?.localLogin !== false;
  return (
    <>
      <PageTitle>{t("nav.me")}</PageTitle>
      <div className="space-y-4">
        <Profile me={me} />
        <InstallCard />
        <Notifications me={me} />
        <FriendsLink />
        <ImportLink />
        {invites && <Invites />}
        {me.isAdmin && <Members me={me} />}
        {provider ? <PasskeysAtProvider issuer={provider} /> : passkeys && <Passkeys />}
        <Sessions />
        <About />
        <Button variant="outline" className="w-full" loading={logout.isPending} onClick={() => logout.mutate()}>
          <LogOut data-icon="inline-start" />
          {t("me.signOut")}
        </Button>
        <DeleteAccount provider={provider} />
      </div>
    </>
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

/** To the friends page, with how many requests wait there. */
function FriendsLink() {
  const { t } = useTranslation();
  const requests = useConnections().data?.incoming.length ?? 0;
  return (
    <Link to="/friends" className="flex items-center gap-3 rounded-xl border bg-card p-4 transition-colors hover:bg-muted">
      <Users className="size-5 text-muted-foreground" aria-hidden />
      <span className="min-w-0 flex-1">
        <span className="block font-medium">{t("friends.title")}</span>
        <span className="block text-sm text-muted-foreground">{t("friends.description")}</span>
      </span>
      {requests > 0 && (
        <span className="rounded-full bg-primary px-2 py-0.5 text-xs font-medium text-primary-foreground">{t("friends.requestCount", { count: requests })}</span>
      )}
      <ChevronRight className="size-4 text-muted-foreground" aria-hidden />
    </Link>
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

function ImportLink() {
  const { t } = useTranslation();
  return (
    <Link to="/import" className="flex items-center gap-3 rounded-xl border bg-card p-4 transition-colors hover:bg-muted">
      <FileUp className="size-5 text-muted-foreground" aria-hidden />
      <span className="min-w-0 flex-1">
        <span className="block font-medium">{t("import.title")}</span>
        <span className="block text-sm text-muted-foreground">{t("import.description")}</span>
      </span>
      <ChevronRight className="size-4 text-muted-foreground" aria-hidden />
    </Link>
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

function Invites() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const invites = useQuery({ queryKey: ["invites"], queryFn: api.invites });
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState<{ link: string; email: string; emailed: boolean }>();
  const create = useMutation({
    meta: { error: false },
    mutationFn: api.createInvite,
    onSuccess: (inv) => {
      setSent(inv);
      setEmail("");
      void qc.invalidateQueries({ queryKey: ["invites"] });
    },
  });
  const revoke = useMutation({
    meta: { error: t("me.revokeFailed") },
    mutationFn: api.deleteInvite,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["invites"] }),
  });
  const date = new Intl.DateTimeFormat(currentLanguage(), { dateStyle: "medium" });
  const count = invites.data?.length ?? 0;
  return (
    <Section title={t("me.invites")} description={t("me.invitesDescription")}>
      <form
        className="flex items-start gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          create.mutate(email);
        }}
      >
        <FloatingInput
          className="flex-1"
          label={t("auth.email")}
          type="email"
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          aria-invalid={create.isError || undefined}
          description={create.isError ? errorMessage(create.error) : undefined}
        />
        <Button type="submit" size="lg" className="h-14 rounded-xl" loading={create.isPending}>
          {t("me.invite")}
        </Button>
      </form>
      {sent && (
        <div className="space-y-1.5">
          <p className="text-sm text-muted-foreground">{sent.emailed ? t("me.inviteEmailed", { email: sent.email }) : t("me.inviteLink")}</p>
          <CopyField value={sent.link} label={t("me.copy")} onCopy={() => toast.success(t("me.copied"))} />
        </div>
      )}
      {invites.isPending ? (
        <Loading className="py-4" />
      ) : (
        count > 0 && (
          <div className="space-y-2">
            <p className="text-sm text-muted-foreground">{t("me.pending", { count })}</p>
            <ul className="divide-y rounded-lg border">
              {invites.data?.map((i) => (
                <li key={i.id} className="flex items-center gap-2 py-2 pr-1 pl-3">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm">{i.email}</p>
                    <p className="text-xs text-muted-foreground">{t("me.expires", { date: date.format(new Date(i.expiresAt)) })}</p>
                  </div>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t("me.revoke")}
                    title={t("me.revoke")}
                    disabled={revoke.isPending}
                    onClick={() => revoke.mutate(i.id)}
                  >
                    <Trash2 />
                  </Button>
                </li>
              ))}
            </ul>
          </div>
        )
      )}
    </Section>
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
