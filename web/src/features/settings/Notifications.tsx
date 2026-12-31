import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useSetMe } from "@kipit-labs/accounts";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";

import { api, type PushKind } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { currentPushSubscription, disablePush, enablePush, pushBlocked, pushNeedsInstall, pushSupported } from "@/lib/push";

import { Page } from "@/features/layout/Page";

import { Toggle } from "./Row";

const kinds: PushKind[] = ["rest", "kudos", "comment", "friend"];

/** Notifications on this device, and which kinds the account gets on all of them. */
export function Notifications() {
  const { t } = useTranslation();
  const me = useMe();
  const setMe = useSetMe();
  const muted = me.pushMuted ?? [];
  const mute = useMutation({
    meta: { error: t("me.saveFailed") },
    mutationFn: (pushMuted: PushKind[]) => api.updateMe({ pushMuted }),
    onSuccess: setMe,
  });
  return (
    <Page title={t("push.title")}>
      <div className="space-y-8">
        <SettingsGroup description={t("push.description")}>
          <ThisDevice />
        </SettingsGroup>
        <SettingsGroup title={t("push.what")}>
          {kinds.map((k) => (
            <Toggle
              key={k}
              label={t(`push.kind.${k}`)}
              checked={!muted.includes(k)}
              disabled={mute.isPending}
              onChange={(on) => mute.mutate(on ? muted.filter((m) => m !== k) : [...muted, k])}
            />
          ))}
        </SettingsGroup>
      </div>
    </Page>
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
