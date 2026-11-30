import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@kipit-labs/kipitidy/dialog";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Section } from "@kipit-labs/kipitidy/section";

import { api } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { deviceLabel } from "@/lib/push";
import { formatRecent } from "@/lib/units";
import { isCancelled, passkeysSupported } from "@/lib/webauthn";

/** Passkeys that sign me in without the password; shown when the server can use them. */
export function Passkeys() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [adding, setAdding] = useState(false);
  const list = useQuery({ queryKey: ["passkeys"], queryFn: api.passkeys });
  const remove = useMutation({
    meta: { error: t("me.passkeys.deleteFailed") },
    mutationFn: api.deletePasskey,
    onSuccess: () => {
      toast.success(t("me.passkeys.deleted"));
      void qc.invalidateQueries({ queryKey: ["passkeys"] });
    },
  });
  const supported = passkeysSupported();
  return (
    <Section title={t("me.passkeys.title")} description={t("me.passkeys.description")}>
      {list.isPending ? (
        <Loading className="py-4" />
      ) : list.data?.length ? (
        <ul aria-label={t("me.passkeys.title")} className="divide-y rounded-lg border">
          {list.data.map((p) => (
            <li key={p.id} className="flex items-center gap-3 py-2 pr-2 pl-3">
              <KeyRound className="size-4 shrink-0 text-muted-foreground" aria-hidden />
              <div className="min-w-0 flex-1">
                <p className="truncate text-sm font-medium">{p.name}</p>
                <p className="truncate text-xs text-muted-foreground">
                  {p.lastUsedAt ? t("me.passkeys.used", { when: formatRecent(p.lastUsedAt) }) : t("me.passkeys.unused")}
                </p>
              </div>
              <ConfirmDialog
                trigger={
                  <Button variant="ghost" size="icon-sm" aria-label={`${t("me.passkeys.delete")}: ${p.name}`} disabled={remove.isPending}>
                    <Trash2 />
                  </Button>
                }
                title={t("me.passkeys.deleteTitle", { name: p.name })}
                description={t("me.passkeys.deleteDescription")}
                confirmLabel={t("me.passkeys.delete")}
                cancelLabel={t("common.cancel")}
                destructive
                onConfirm={() => remove.mutate(p.id)}
              />
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-sm text-muted-foreground">{t("me.passkeys.none")}</p>
      )}
      {!supported && <p className="text-sm text-muted-foreground">{t("me.passkeys.unsupported")}</p>}
      <Dialog open={adding} onOpenChange={setAdding}>
        <DialogTrigger asChild>
          <Button variant="outline" className="w-full" disabled={!supported}>
            <KeyRound data-icon="inline-start" />
            {t("me.passkeys.add")}
          </Button>
        </DialogTrigger>
        <DialogContent>{adding && <AddPasskey onDone={() => setAdding(false)} />}</DialogContent>
      </Dialog>
    </Section>
  );
}

function AddPasskey({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [name, setName] = useState(() => deviceLabel(t, navigator.userAgent));
  const [password, setPassword] = useState("");
  const add = useMutation({
    meta: { error: false },
    mutationFn: () => api.addPasskey(password, name.trim()),
    onSuccess: (p) => {
      toast.success(t("me.passkeys.added", { name: p.name }));
      void qc.invalidateQueries({ queryKey: ["passkeys"] });
      onDone();
    },
  });
  // Closing the browser's prompt isn't an error worth showing.
  const error = add.isError && !isCancelled(add.error) ? errorMessage(add.error) : undefined;
  return (
    <form
      className="contents"
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate();
      }}
    >
      <DialogHeader>
        <DialogTitle>{t("me.passkeys.add")}</DialogTitle>
        <DialogDescription>{t("me.passkeys.addDescription")}</DialogDescription>
      </DialogHeader>
      <FloatingInput label={t("me.passkeys.name")} required maxLength={60} value={name} onChange={(e) => setName(e.target.value)} />
      <FloatingInput
        label={t("auth.password")}
        type="password"
        autoComplete="current-password"
        required
        autoFocus
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        aria-invalid={!!error || undefined}
        description={error}
      />
      <DialogFooter>
        <Button type="submit" loading={add.isPending}>
          {t("me.passkeys.continue")}
        </Button>
      </DialogFooter>
    </form>
  );
}
