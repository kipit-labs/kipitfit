import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { KeyRound } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { CardContent } from "@kipit-labs/kipitidy/card";
import { Loading } from "@kipit-labs/kipitidy/loading";

import { api, ApiError } from "@/lib/api";
import { authQuery } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { isCancelled, passkeysSupported } from "@/lib/webauthn";

import { Form, PasswordInput, Shell } from "./Auth";
import { useSignIn } from "./useSignIn";

/**
 * The provider's sign-in has the email of an account made here: the person proves it is theirs with its password or
 * a passkey before the two are linked, or chooses not to. The provider doesn't verify emails: the email proves nothing.
 */
export function LinkAccount() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const pending = useQuery({ queryKey: ["auth", "link"], queryFn: api.pendingLink, retry: false, staleTime: Infinity });
  const state = useQuery(authQuery).data;
  const [password, setPassword] = useState("");
  const link = useSignIn(api.linkAccount);
  const passkey = useSignIn(api.linkPasskey);
  const cancel = useMutation({ meta: { error: false }, mutationFn: api.cancelLink, onSettled: () => navigate("/", { replace: true }) });

  if (pending.isPending) return <Loading className="min-h-svh items-center" />;
  if (!pending.data)
    return (
      <Shell title={t("auth.linkExpiredTitle")} subtitle={t("errors.link_expired")}>
        <CardContent>
          <Button asChild size="lg" className="h-11 w-full rounded-xl">
            <Link to="/" replace>
              {t("auth.loginSubmit")}
            </Link>
          </Button>
        </CardContent>
      </Shell>
    );

  const { email, passkeys } = pending.data;
  const provider = state?.oidc ? new URL(state.oidc).host : "";
  const wrong = link.error instanceof ApiError && link.error.code === "invalid_credentials";
  const busy = link.isPending || passkey.isPending || cancel.isPending;
  return (
    <Shell title={t("auth.linkTitle")} subtitle={t("auth.linkSubtitle", { email, provider })}>
      <Form
        onSubmit={() => link.mutate(password, { onSuccess: () => navigate("/", { replace: true }) })}
        pending={link.isPending}
        error={wrong ? null : link.error}
        submit={t("auth.linkSubmit")}
      >
        {/* Lets password managers fill in this account's password. */}
        <input type="email" autoComplete="username" value={email} readOnly hidden />
        <PasswordInput value={password} onChange={setPassword} />
        {wrong && (
          <p role="alert" className="text-sm text-destructive">
            {t("auth.linkWrongPassword")}
          </p>
        )}
      </Form>
      <CardContent className="space-y-3">
        {passkeys && passkeysSupported() && (
          <>
            <Button
              variant="outline"
              size="lg"
              className="h-11 w-full rounded-xl"
              loading={passkey.isPending}
              disabled={busy}
              onClick={() => passkey.mutate(undefined, { onSuccess: () => navigate("/", { replace: true }) })}
            >
              <KeyRound data-icon="inline-start" />
              {t("auth.linkPasskey")}
            </Button>
            {passkey.isError && !isCancelled(passkey.error) && (
              <p role="alert" className="text-sm text-destructive">
                {errorMessage(passkey.error)}
              </p>
            )}
          </>
        )}
        <Button variant="ghost" className="w-full" disabled={busy} onClick={() => cancel.mutate()}>
          {t("auth.linkCancel")}
        </Button>
      </CardContent>
    </Shell>
  );
}
