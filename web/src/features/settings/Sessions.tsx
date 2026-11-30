import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { LogOut } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Section } from "@kipit-labs/kipitidy/section";

import { api, type Session } from "@/lib/api";
import { deviceLabel } from "@/lib/push";
import { formatRecent } from "@/lib/units";

/** The browsers I'm signed in on, to sign out one I lost or no longer use. */
export function Sessions() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["sessions"], queryFn: api.sessions });
  const name = (s: Session) => deviceLabel(t, s.userAgent);
  const done = (message: string) => {
    toast.success(message);
    void qc.invalidateQueries({ queryKey: ["sessions"] });
  };
  const one = useMutation({
    meta: { error: t("me.sessions.failed") },
    mutationFn: (s: Session) => api.signOutSession(s.id),
    onSuccess: (_, s) => done(t("me.sessions.signedOut", { device: name(s) })),
  });
  const others = useMutation({
    meta: { error: t("me.sessions.failed") },
    mutationFn: api.signOutOthers,
    onSuccess: () => done(t("me.sessions.signedOutOthers")),
  });
  const sessions = list.data ?? [];
  return (
    <Section title={t("me.sessions.title")} description={t("me.sessions.description")}>
      {list.isPending ? (
        <Loading className="py-4" />
      ) : (
        <ul aria-label={t("me.sessions.title")} className="divide-y rounded-lg border">
          {sessions.map((s) => (
            <li key={s.id} className="flex items-center gap-2 py-2 pr-2 pl-3">
              <div className="min-w-0 flex-1">
                <p className="truncate text-sm font-medium">{name(s)}</p>
                <p className="truncate text-xs text-muted-foreground">{t("me.sessions.lastActive", { when: formatRecent(s.lastSeenAt ?? s.createdAt) })}</p>
              </div>
              {s.current ? (
                <span className="rounded-full bg-muted px-2 py-0.5 text-xs font-medium">{t("me.sessions.thisDevice")}</span>
              ) : (
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`${t("me.signOut")}: ${name(s)}`}
                  title={t("me.signOut")}
                  disabled={one.isPending}
                  onClick={() => one.mutate(s)}
                >
                  <LogOut />
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {sessions.length > 1 && (
        <Button variant="outline" className="w-full" loading={others.isPending} onClick={() => others.mutate()}>
          {t("me.sessions.signOutOthers")}
        </Button>
      )}
    </Section>
  );
}
