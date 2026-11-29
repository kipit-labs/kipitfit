import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent, type ReactNode } from "react";
import { KeyRound } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useLocation, useNavigate, useSearchParams } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@kipit-labs/kipitidy/card";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";

import { api, type AuthState, type User } from "@/lib/api";
import { authQuery } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { isCancelled, passkeysSupported } from "@/lib/webauthn";

function Shell({ title, subtitle, footer, children }: { title: string; subtitle?: string; footer?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex min-h-svh items-center justify-center bg-muted/40 p-4">
      <div className="w-full max-w-sm space-y-6">
        <p className="flex items-center justify-center gap-2 font-heading text-2xl font-semibold">
          <img src="/icon.svg" alt="" className="size-8" />
          kipitfit
        </p>
        <Card>
          <CardHeader>
            {/* The kit's CardTitle is a div: screen readers need the page's heading. */}
            <CardTitle>
              <h1>{title}</h1>
            </CardTitle>
            {subtitle && <CardDescription>{subtitle}</CardDescription>}
          </CardHeader>
          {children}
        </Card>
        {footer && <p className="text-center text-sm text-muted-foreground">{footer}</p>}
      </div>
    </div>
  );
}

/** "Question? Link", under a sign-in card. */
function Switch({ question, to, link }: { question: string; to: string; link: string }) {
  return (
    <>
      {question}{" "}
      <Link to={to} className="font-medium text-primary underline-offset-4 hover:underline">
        {link}
      </Link>
    </>
  );
}

/** A credentials form: signs in with what mutationFn returns. */
function useSignIn<T>(mutationFn: (v: T) => Promise<User>) {
  const qc = useQueryClient();
  return useMutation({
    meta: { error: false },
    mutationFn,
    onSuccess: (user) => qc.setQueryData(authQuery.queryKey, (old?: AuthState) => ({ registrationOpen: false, ...old, setupRequired: false, user })),
  });
}

function Form({
  onSubmit,
  pending,
  error,
  submit,
  children,
}: {
  onSubmit: () => void;
  pending: boolean;
  error: unknown;
  submit: string;
  children: ReactNode;
}) {
  return (
    <form
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        onSubmit();
      }}
    >
      <CardContent className="space-y-4">
        {children}
        {error != null && (
          <p role="alert" className="text-sm text-destructive">
            {errorMessage(error)}
          </p>
        )}
        <Button type="submit" size="lg" className="mt-2 h-11 w-full rounded-xl" loading={pending}>
          {submit}
        </Button>
      </CardContent>
    </form>
  );
}

function PasswordInput({ value, onChange, isNew }: { value: string; onChange: (v: string) => void; isNew?: boolean }) {
  const { t } = useTranslation();
  return (
    <FloatingInput
      label={t("auth.password")}
      type="password"
      required
      minLength={isNew ? 10 : undefined}
      autoComplete={isNew ? "new-password" : "current-password"}
      description={isNew ? t("auth.passwordHint", { min: 10 }) : undefined}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  );
}

export function Setup() {
  const { t } = useTranslation();
  const [f, setF] = useState({ setupToken: "", email: "", name: "", password: "" });
  const set = (k: keyof typeof f) => (v: string) => setF({ ...f, [k]: v });
  const setup = useSignIn(api.setup);
  return (
    <Shell title={t("auth.setupTitle")} subtitle={t("auth.setupSubtitle")}>
      <Form onSubmit={() => setup.mutate(f)} pending={setup.isPending} error={setup.error} submit={t("auth.setupSubmit")}>
        <FloatingInput
          label={t("auth.setupToken")}
          required
          autoFocus
          autoComplete="off"
          value={f.setupToken}
          onChange={(e) => set("setupToken")(e.target.value)}
        />
        <FloatingInput label={t("auth.name")} autoComplete="name" value={f.name} onChange={(e) => set("name")(e.target.value)} />
        <FloatingInput
          label={t("auth.email")}
          type="email"
          required
          autoComplete="email"
          value={f.email}
          onChange={(e) => set("email")(e.target.value)}
        />
        <PasswordInput isNew value={f.password} onChange={set("password")} />
      </Form>
    </Shell>
  );
}

export function Login() {
  const { t } = useTranslation();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const login = useSignIn(api.login);
  const state = useQuery(authQuery).data;
  const open = state?.registrationOpen;
  const passkeys = state?.passkeys && passkeysSupported();
  const local = state?.localLogin !== false;
  return (
    <Shell
      title={t("auth.loginTitle")}
      subtitle={t("auth.loginSubtitle")}
      footer={open && <Switch question={t("auth.noAccount")} to="/register" link={t("auth.registerLink")} />}
    >
      {state?.oidc && <ProviderSignIn provider={new URL(state.oidc).host} local={local} />}
      {local && (
        <Form
          onSubmit={() => login.mutate({ email, password })}
          pending={login.isPending}
          error={login.error}
          submit={t("auth.loginSubmit")}
        >
          <FloatingInput
            label={t("auth.email")}
            type="email"
            required
            autoFocus
            autoComplete="username"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
          <PasswordInput value={password} onChange={setPassword} />
          {state?.mail && (
            <Link to="/forgot" className="block text-right text-sm font-medium text-primary underline-offset-4 hover:underline">
              {t("auth.forgotLink")}
            </Link>
          )}
        </Form>
      )}
      {local && passkeys && <PasskeySignIn />}
    </Shell>
  );
}

/** Sign-in at the OpenID Connect provider (kipitid): a full-page trip there and back to this page. A sign-in that
 * failed comes back with ?error=<code>. */
function ProviderSignIn({ provider, local }: { provider: string; local: boolean }) {
  const { t, i18n } = useTranslation();
  const { pathname } = useLocation();
  const [params] = useSearchParams();
  const error = params.get("error");
  return (
    <CardContent className="space-y-3">
      <Button asChild size="lg" className="h-11 w-full rounded-xl">
        <a href={`/api/auth/oidc/start?next=${encodeURIComponent(pathname)}`}>{t("auth.oidcSignIn", { provider })}</a>
      </Button>
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {i18n.exists(`errors.${error}`) ? t(`errors.${error}`) : t("errors.oidc_refused")}
        </p>
      )}
      {local && <p className="text-center text-xs text-muted-foreground uppercase">{t("auth.or")}</p>}
    </CardContent>
  );
}

/** Sign-in without an email: the browser offers the passkeys it holds for the app. */
function PasskeySignIn() {
  const { t } = useTranslation();
  const login = useSignIn(api.loginPasskey);
  return (
    <CardContent className="space-y-3">
      <p className="text-center text-xs text-muted-foreground uppercase">{t("auth.or")}</p>
      <Button variant="outline" size="lg" className="h-11 w-full rounded-xl" loading={login.isPending} onClick={() => login.mutate()}>
        <KeyRound data-icon="inline-start" />
        {t("auth.passkeySignIn")}
      </Button>
      {login.isError && !isCancelled(login.error) && (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(login.error)}
        </p>
      )}
    </CardContent>
  );
}

/** Sign-up for anyone, when the hoster turned registration on. */
export function Register() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [f, setF] = useState({ email: "", name: "", password: "" });
  const set = (k: keyof typeof f) => (v: string) => setF({ ...f, [k]: v });
  const register = useSignIn(api.register);
  return (
    <Shell
      title={t("auth.registerTitle")}
      subtitle={t("auth.registerSubtitle")}
      footer={<Switch question={t("auth.haveAccount")} to="/" link={t("auth.loginLink")} />}
    >
      <Form
        onSubmit={() => register.mutate(f, { onSuccess: () => navigate("/", { replace: true }) })}
        pending={register.isPending}
        error={register.error}
        submit={t("auth.registerSubmit")}
      >
        <FloatingInput label={t("auth.name")} autoFocus autoComplete="name" value={f.name} onChange={(e) => set("name")(e.target.value)} />
        <FloatingInput
          label={t("auth.email")}
          type="email"
          required
          autoComplete="email"
          value={f.email}
          onChange={(e) => set("email")(e.target.value)}
        />
        <PasswordInput isNew value={f.password} onChange={set("password")} />
      </Form>
    </Shell>
  );
}

export function AcceptInvite() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const accept = useSignIn(api.acceptInvite);
  return (
    <Shell title={t("auth.inviteTitle")} subtitle={t("auth.inviteSubtitle")}>
      <Form
        onSubmit={() =>
          accept.mutate({ token: params.get("token") ?? "", name, password }, { onSuccess: () => navigate("/", { replace: true }) })
        }
        pending={accept.isPending}
        error={accept.error}
        submit={t("auth.inviteSubmit")}
      >
        <FloatingInput label={t("auth.name")} autoFocus autoComplete="name" value={name} onChange={(e) => setName(e.target.value)} />
        <PasswordInput isNew value={password} onChange={setPassword} />
      </Form>
    </Shell>
  );
}

/** Asks for an emailed link to choose a new password; says the same whether or not the email has an account. */
export function ForgotPassword() {
  const { t } = useTranslation();
  const [email, setEmail] = useState("");
  const forgot = useMutation({ meta: { error: false }, mutationFn: api.forgotPassword });
  const back = (
    <Link to="/" className="font-medium text-primary underline-offset-4 hover:underline">
      {t("auth.backToLogin")}
    </Link>
  );
  return (
    <Shell title={t("auth.forgotTitle")} subtitle={t("auth.forgotSubtitle")} footer={back}>
      {forgot.isSuccess ? (
        <CardContent>
          <p role="status" className="text-sm">
            {t("auth.forgotSent", { email })}
          </p>
        </CardContent>
      ) : (
        <Form onSubmit={() => forgot.mutate(email)} pending={forgot.isPending} error={forgot.error} submit={t("auth.forgotSubmit")}>
          <FloatingInput
            label={t("auth.email")}
            type="email"
            required
            autoFocus
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </Form>
      )}
    </Shell>
  );
}

/** Sets a new password from the emailed link, then signs in. */
export function ResetPassword() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [password, setPassword] = useState("");
  const reset = useSignIn(api.resetPassword);
  return (
    <Shell title={t("auth.resetTitle")} subtitle={t("auth.resetSubtitle")}>
      <Form
        onSubmit={() => reset.mutate({ token: params.get("token") ?? "", password }, { onSuccess: () => navigate("/", { replace: true }) })}
        pending={reset.isPending}
        error={reset.error}
        submit={t("auth.resetSubmit")}
      >
        <PasswordInput isNew value={password} onChange={setPassword} />
      </Form>
    </Shell>
  );
}
