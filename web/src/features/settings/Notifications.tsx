import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId } from "react";
import { useTranslation } from "react-i18next";
import { Section } from "@kipit-labs/kipitidy/section";
import { Switch } from "@kipit-labs/kipitidy/switch";

import { api, type AuthState, type PushKind, type User } from "@/lib/api";
import { authQuery } from "@/lib/auth";
import { currentPushSubscription, disablePush, enablePush, pushBlocked, pushNeedsInstall, pushSupported } from "@/lib/push";

const kinds: PushKind[] = ["rest", "kudos", "comment", "friend"];

/** Notifications on this device, and which kinds the account gets on all of them. */
export function Notifications({ me }: { me: User }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const muted = me.pushMuted ?? [];
  const mute = useMutation({
    meta: { error: t("me.saveFailed") },
    mutationFn: (pushMuted: PushKind[]) => api.updateMe({ pushMuted }),
    onSuccess: (user) => qc.setQueryData(authQuery.queryKey, (old?: AuthState) => ({ registrationOpen: false, ...old, setupRequired: false, user })),
  });
  return (
    <Section title={t("push.title")} description={t("push.description")}>
      <ThisDevice />
      {kinds.map((k) => (
        <Toggle
          key={k}
          label={t(`push.kind.${k}`)}
          checked={!muted.includes(k)}
          disabled={mute.isPending}
          onChange={(on) => mute.mutate(on ? muted.filter((m) => m !== k) : [...muted, k])}
        />
      ))}
    </Section>
  );
}

function ThisDevice() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const supported = pushSupported();
  const server = useQuery({ queryKey: ["push"], queryFn: api.push, enabled: supported });
  const mine = useQuery({ queryKey: ["push", "this"], queryFn: currentPushSubscription, enabled: supported });
  const on = !!mine.data && !!server.data?.devices.some((d) => d.endpoint === mine.data?.endpoint);
  const toggle = useMutation({
    meta: { error: t("push.failed") },
    mutationFn: async (want: boolean) => (want ? enablePush(server.data!.publicKey) : disablePush().then(() => true)),
    onSettled: () => qc.invalidateQueries({ queryKey: ["push"] }),
  });
  if (!supported) return <p className="text-sm text-muted-foreground">{t(pushNeedsInstall() ? "push.needsInstall" : "push.unsupported")}</p>;
  if (pushBlocked() || toggle.data === false) return <p className="text-sm text-muted-foreground">{t("push.blocked")}</p>;
  return <Toggle label={t("push.thisDevice")} checked={on} disabled={!server.data || mine.isPending || toggle.isPending} onChange={(v) => toggle.mutate(v)} />;
}

function Toggle({ label, checked, disabled, onChange }: { label: string; checked: boolean; disabled?: boolean; onChange: (on: boolean) => void }) {
  const id = useId();
  return (
    <div className="flex items-center justify-between gap-4">
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      <Switch id={id} checked={checked} disabled={disabled} onCheckedChange={onChange} />
    </div>
  );
}
