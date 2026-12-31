import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { AccountPage, Setting, useErrorToast, useUpdateMe } from "@kipit-labs/accounts";
import { InstallCard } from "@kipit-labs/kipitidy/install-card";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";
import { ThemeSelect } from "@kipit-labs/kipitidy/theme-select";
import { AppVisibility, VisibilityPicker } from "@kipit-labs/social";

import { api, type User } from "@/lib/api";
import { authQuery, useMe } from "@/lib/auth";

/** The account: the person's profile with the theme and who sees their workouts, how they sign in, their devices and
 * agents, and the deletion. */
export function Account() {
  const { t } = useTranslation();
  return (
    <AccountPage
      profile={
        <>
          <Setting label={t("settings.theme")}>
            <ThemeSelect size="sm" />
          </Setting>
          <WhoSees />
        </>
      }
    >
      <InstallCard
        title={t("install.title")}
        description={t("install.description")}
        iosDescription={t("install.ios")}
        installLabel={t("install.install")}
        failedLabel={t("errors.generic")}
      />
      <Credit />
    </AccountPage>
  );
}

/** Who sees the workouts: kipitfit's own choice or, once a sync brought kipitid's, that one. */
function WhoSees() {
  const { t } = useTranslation();
  const me = useMe();
  const toastError = useErrorToast();
  // null: the same as kipitid.
  const update = useUpdateMe<Omit<User, "visibility"> & { visibility: User["visibility"] | null }>(toastError(t("me.saveFailed")));
  const { atKipitid } = useQuery(authQuery).data ?? {};
  const save = (visibility: User["visibility"] | null) => update.mutate({ visibility });
  if (!atKipitid || !me.kipitidVisibility) return <VisibilityPicker legend={t("me.visibility")} of="profile" value={me.visibility} onChange={save} />;
  return (
    <fieldset>
      <legend className="mb-2 text-sm font-medium">{t("me.visibility")}</legend>
      <AppVisibility
        value={me.visibility}
        kipitid={me.kipitidVisibility}
        own={me.visibilityFrom !== "kipitid"}
        kept={me.visibilityFrom === "link"}
        onChange={save}
      />
    </fieldset>
  );
}

/** The credit the exercise pack's licence asks for. */
function Credit() {
  const { t } = useTranslation();
  const pack = useQuery({ queryKey: ["library"], queryFn: api.library, staleTime: Infinity }).data?.pack;
  if (!pack?.credit) return null;
  return (
    <SettingsGroup title={t("me.about")}>
      <a href={pack.creditUrl} target="_blank" rel="noopener" className="block underline underline-offset-4">
        {pack.credit}
      </a>
    </SettingsGroup>
  );
}
