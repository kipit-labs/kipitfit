import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Section } from "@kipit-labs/kipitidy/section";

import { api, type Member, type User } from "@/lib/api";

/** For admins: every account, and who else may run the instance. */
export function Members({ me }: { me: User }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const members = useQuery({ queryKey: ["members"], queryFn: api.members });
  const promote = useMutation({
    meta: { error: t("me.makeAdminFailed") },
    mutationFn: (m: Member) => api.makeAdmin(m.id),
    onSuccess: (_, m) => {
      toast.success(t("me.madeAdmin", { name: m.name }));
      void qc.invalidateQueries({ queryKey: ["members"] });
    },
  });
  return (
    <Section title={t("me.members")} description={t("me.membersDescription")}>
      {members.isPending ? (
        <Loading className="py-4" />
      ) : (
        <ul aria-label={t("me.members")} className="divide-y rounded-lg border">
          {members.data?.map((m) => (
            <li key={m.id} className="flex items-center gap-2 py-2 pr-2 pl-3">
              <div className="min-w-0 flex-1">
                <p className="truncate text-sm font-medium">{m.id === me.id ? `${m.name} (${t("me.you")})` : m.name}</p>
                {/* No email: someone of kipitid who never signed in here. */}
                <p className="truncate text-xs text-muted-foreground">{m.email || t("friends.notJoinedShort")}</p>
              </div>
              {m.isAdmin ? (
                <span className="rounded-full bg-muted px-2 py-0.5 text-xs font-medium">{t("me.admin")}</span>
              ) : !m.email ? null : (
                <ConfirmDialog
                  trigger={
                    <Button size="sm" variant="outline" aria-label={`${t("me.makeAdmin")}: ${m.name}`} disabled={promote.isPending}>
                      {t("me.makeAdmin")}
                    </Button>
                  }
                  title={t("me.makeAdminTitle", { name: m.name })}
                  description={t("me.makeAdminDescription")}
                  confirmLabel={t("me.makeAdmin")}
                  cancelLabel={t("common.cancel")}
                  onConfirm={() => promote.mutate(m)}
                />
              )}
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}
