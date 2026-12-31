import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useErrorToast, useUpdateMe } from "@kipit-labs/accounts";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";

import type { User } from "@/lib/api";
import { authQuery, useMe } from "@/lib/auth";

import { Page } from "@/features/layout/Page";
import { PlatesFields } from "@/features/plates/PlatesFields";

import { Row, Toggle } from "./Row";

/** How the live workout counts and suggests: the unit, the next weight, the bar and plates the calculator loads. */
export function Training() {
  const { t } = useTranslation();
  const me = useMe();
  const toastError = useErrorToast();
  const update = useUpdateMe<User>(toastError(t("me.saveFailed")));
  const atKipitid = useQuery(authQuery).data?.atKipitid;
  return (
    <Page title={t("settings.training")}>
      <div className="space-y-8">
        <SettingsGroup title={t("settings.weights")}>
          {/* kipitid keeps the unit too, as the account page says. */}
          {!atKipitid && (
            <Row label={t("me.unit")}>
              <Segmented aria-label={t("me.unit")} value={me.unit} onValueChange={(v) => update.mutate({ unit: v as User["unit"] })}>
                <SegmentedItem value="kg">kg</SegmentedItem>
                <SegmentedItem value="lb">lb</SegmentedItem>
              </Segmented>
            </Row>
          )}
          <Toggle
            label={t("suggest.on")}
            hint={t("suggest.description")}
            checked={!me.suggestOff}
            disabled={update.isPending}
            onChange={(on) => update.mutate({ suggestOff: !on })}
          />
        </SettingsGroup>
        <SettingsGroup title={t("plates.mine")} description={t("plates.mineDescription")}>
          <PlatesFields />
        </SettingsGroup>
      </div>
    </Page>
  );
}
