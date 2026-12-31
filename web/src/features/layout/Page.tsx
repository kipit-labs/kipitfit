import { useState, type ComponentProps, type ReactNode } from "react";
import type { AccountsPageParts } from "@kipit-labs/accounts";
import { useQuery } from "@tanstack/react-query";
import { ShieldCheck } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useLocation, useMatches, useNavigate } from "react-router";
import { cn } from "cn";
import { LinkCard } from "@kipit-labs/kipitidy/link-card";
import { TopBar } from "@kipit-labs/kipitidy/top-bar";

import { authQuery, useSignedIn } from "@/lib/auth";

/** A route's `handle`: how wide its page may grow from md (a Tailwind max-width class), else `max-w-6xl`. */
export type PageHandle = { width?: string };

/** A page's content, as wide as its route says. */
export function Body({ className, ...props }: ComponentProps<"div">) {
  const width = useMatches()
    .map((m) => (m.handle as PageHandle | undefined)?.width)
    .filter(Boolean)
    .at(-1);
  return <div className={cn("mx-auto w-full flex-1 px-4 pt-6 pb-8", width ?? "max-w-6xl", className)} {...props} />;
}

/**
 * A page: its title in the bar, after the way back (`parent`), with its actions, over its content. Pass `named` when the
 * content has the title as its heading too. A shared link's page, signed out, has PublicLayout's bar instead.
 */
export function Page({ title, parent, named, actions, children }: { title: string; parent?: ComponentProps<typeof TopBar>["crumbs"][number]; named?: boolean; actions?: ReactNode; children: ReactNode }) {
  const { t } = useTranslation();
  // As it opened: at sign-out a page can render once more before it goes, and changing layout would start its content
  // over without the person it is about.
  const [signedIn] = useState(useSignedIn());
  if (!signedIn) return children;
  return (
    <>
      {/* Phones have the tab bar. The bar makes a heading of a string alone. */}
      <TopBar trigger="md" triggerLabel={t("nav.sidebar")} crumbs={[...(parent ? [parent] : []), { label: named ? <span className="truncate">{title}</span> : title }]} actions={actions} />
      <Body>{children}</Body>
    </>
  );
}

/** The way back to a list, where it was left; a direct visit has no history to go back to. */
export function BackLink({ to, onClick, ...props }: Omit<ComponentProps<typeof Link>, "to"> & { to: string }) {
  const navigate = useNavigate();
  const first = useLocation().key === "default";
  return (
    <Link
      to={to}
      replace={first}
      onClick={(e) => {
        onClick?.(e);
        // A click meant for a new tab stays the link's.
        if (first || e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        e.preventDefault();
        void navigate(-1);
      }}
      {...props}
    />
  );
}

/** How the accounts package lays out its signed-in pages: the account, the people, the audit log. */
export function AccountsLayout({ title, description, actions, children }: AccountsPageParts) {
  const admin = useLocation().pathname.startsWith("/admin");
  return (
    <Page title={title} actions={actions}>
      <div className="space-y-6">
        {admin && <AdminAtProvider />}
        {description && <p className="text-sm text-muted-foreground">{description}</p>}
        {children}
      </div>
    </Page>
  );
}

/** Connected to kipitid, the accounts are its: its admin sits beside its account page. */
function AdminAtProvider() {
  const { t } = useTranslation();
  const account = useQuery(authQuery).data?.account;
  if (!account) return null;
  return (
    <LinkCard
      href={new URL("admin", account).href}
      icon={ShieldCheck}
      heading={t("admin.atProvider", { provider: new URL(account).host })}
      description={t("admin.atProviderDescription")}
    />
  );
}
