import { useQuery } from "@tanstack/react-query";
import { ShieldCheck } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Navigate, Outlet, useLocation } from "react-router";
import { AdminGate, AuditLog } from "@kipit-labs/accounts";
import { LinkCard } from "@kipit-labs/kipitidy/link-card";

import { isAdmin } from "@/lib/api";
import { authQuery, useMe } from "@/lib/auth";

export { Invites as AdminInvites, Members as AdminMembers } from "@kipit-labs/accounts";

/** The security events, filtered by the page's query string. */
export function AdminAudit() {
  return <AuditLog search={useLocation().search} />;
}

/** The admin's pages: people, invites and the audit log. They need a second factor, passed within the last minutes. */
export function AdminLayout() {
  const { t } = useTranslation();
  const me = useMe();
  const account = useQuery(authQuery).data?.account;
  if (!isAdmin(me)) return <Navigate to="/settings" replace />;
  return (
    <AdminGate>
      {/* Connected to kipitid, the accounts are its: its admin sits beside its account page. */}
      {account && (
        <LinkCard
          href={new URL("admin", account).href}
          icon={ShieldCheck}
          heading={t("admin.atProvider", { provider: new URL(account).host })}
          description={t("admin.atProviderDescription")}
          className="mb-6"
        />
      )}
      <Outlet />
    </AdminGate>
  );
}
