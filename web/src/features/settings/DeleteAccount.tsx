import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { DangerZone } from "@kipit-labs/kipitidy/danger-zone";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@kipit-labs/kipitidy/dialog";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";

import { ApiError, api } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

/**
 * Deletes the account and everything in it, once the password is typed. An account the provider made (provider is its
 * issuer) has no password: a sign-in there in the last minutes confirms instead.
 */
export function DeleteAccount({ provider }: { provider?: string }) {
  const { t } = useTranslation();
  return (
    <DangerZone title={t("me.deleteTitle")} description={t("me.deleteDescription")}>
      <Dialog>
        <DialogTrigger asChild>
          <Button variant="destructive" className="w-full">
            {t("me.deleteAccount")}
          </Button>
        </DialogTrigger>
        <DialogContent>
          {/* Unmounts when closed: the password doesn't stay. */}
          {provider ? <DeleteAfterSignIn provider={new URL(provider).host} /> : <DeleteForm />}
        </DialogContent>
      </Dialog>
    </DangerZone>
  );
}

function useDelete(password?: string) {
  const qc = useQueryClient();
  return useMutation({
    meta: { error: false },
    mutationFn: () => api.deleteMe(password),
    // Back to sign-in, as on sign-out.
    onSuccess: () => qc.resetQueries(),
  });
}

function DeleteForm() {
  const { t } = useTranslation();
  const [password, setPassword] = useState("");
  const remove = useDelete(password);
  return (
    <form
      className="contents"
      onSubmit={(e) => {
        e.preventDefault();
        remove.mutate();
      }}
    >
      <DialogHeader>
        <DialogTitle>{t("me.deleteConfirmTitle")}</DialogTitle>
        <DialogDescription>{t("me.deleteConfirmDescription")}</DialogDescription>
      </DialogHeader>
      <FloatingInput
        label={t("auth.password")}
        type="password"
        autoComplete="current-password"
        required
        autoFocus
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        aria-invalid={remove.isError || undefined}
        description={remove.isError ? errorMessage(remove.error) : undefined}
      />
      <DialogFooter>
        <Button type="submit" variant="destructive" loading={remove.isPending}>
          {t("me.deleteForever")}
        </Button>
      </DialogFooter>
    </form>
  );
}

/** Deleting an account without a password: the server asks for a fresh sign-in at the provider when the last is old. */
function DeleteAfterSignIn({ provider }: { provider: string }) {
  const { t } = useTranslation();
  const remove = useDelete();
  const reauth = remove.error instanceof ApiError && remove.error.code === "reauth_required";
  return (
    <>
      <DialogHeader>
        <DialogTitle>{t("me.deleteConfirmTitle")}</DialogTitle>
        <DialogDescription>{t("me.deleteConfirmProviderDescription", { provider })}</DialogDescription>
      </DialogHeader>
      {remove.isError && (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(remove.error)}
        </p>
      )}
      <DialogFooter>
        {reauth ? (
          <Button asChild>
            {/* A full-page trip: back on this page, the sign-in is fresh. */}
            <a href="/api/auth/oidc/start?prompt=login&next=%2Fsettings">{t("me.signInAgain")}</a>
          </Button>
        ) : (
          <Button variant="destructive" loading={remove.isPending} onClick={() => remove.mutate()}>
            {t("me.deleteForever")}
          </Button>
        )}
      </DialogFooter>
    </>
  );
}
