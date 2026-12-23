import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { PersonRow } from "@kipit-labs/kipitidy/person-row";
import { Section } from "@kipit-labs/kipitidy/section";
import { Skeleton } from "@kipit-labs/kipitidy/skeleton";
import { BlockButton, ConnectionsList, FriendButton, PersonLink, useNotJoined, usePicture, useProfile } from "@kipit-labs/social";

import { ApiError } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";


// A user id is a ULID: in a pasted profile link or on its own.
const idPattern = /[0-9A-HJKMNP-TV-Z]{26}/i;

/** Your link to share, a friend's to paste, and your friends and requests. */
export function Friends() {
  const { t } = useTranslation();
  return (
    <>
      <PageHeader title={t("friends.title")} className="mb-6" />
      <div className="space-y-4">
        <MyLink />
        <AddFriend />
        <ConnectionsList />
      </div>
    </>
  );
}

function MyLink() {
  const { t } = useTranslation();
  const me = useMe();
  return (
    <Section title={t("friends.linkTitle")} description={t("friends.linkDescription")}>
      <CopyField value={`${location.origin}/users/${me.id}`} label={t("me.copy")} onCopy={() => toast.success(t("friends.copied"))} />
    </Section>
  );
}

/** Looks a user up by the profile link or id a friend sent. */
function AddFriend() {
  const { t } = useTranslation();
  const me = useMe();
  const notJoined = useNotJoined();
  const picture = usePicture();
  const [input, setInput] = useState("");
  const id = input.match(idPattern)?.[0].toUpperCase();
  const own = id === me.id;
  const profile = useProfile(id && !own ? id : undefined);
  let result = null;
  if (own) result = <p className="text-sm text-muted-foreground">{t("friends.ownId")}</p>;
  else if (profile.isError)
    result = (
      <p role="alert" className="text-sm text-muted-foreground">
        {profile.error instanceof ApiError && profile.error.status === 404 ? t("friends.notFound") : errorMessage(profile.error)}
      </p>
    );
  else if (profile.data)
    result = (
      <div className="flex items-center gap-3">
        <PersonLink person={profile.data.user} className="min-w-0 flex-1 rounded-md">
          <PersonRow
            person={{ ...profile.data.user, name: profile.data.user.name || t("friends.noName") }}
            src={picture(profile.data.user)}
            meta={notJoined(profile.data.user)}
          />
        </PersonLink>
        <FriendButton person={profile.data.user} relation={profile.data.relation} />
        {profile.data.relation === "blocked" && <BlockButton person={profile.data.user} relation="blocked" />}
      </div>
    );
  else if (id) result = <Skeleton className="h-9" />;
  else if (input.trim()) result = <p className="text-sm text-muted-foreground">{t("friends.notAnId")}</p>;
  return (
    <Section title={t("friends.addTitle")} description={t("friends.addDescription")}>
      <FloatingInput label={t("friends.idLabel")} value={input} onChange={(e) => setInput(e.target.value)} spellCheck={false} autoComplete="off" />
      {result}
    </Section>
  );
}
