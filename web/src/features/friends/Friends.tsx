import { Share2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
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

/** Your requests and friends, then how to add one: your link to send, theirs to paste. */
export function Friends() {
  const { t } = useTranslation();
  return (
    <>
      <PageHeader
        title={t("friends.title")}
        // From md the sidebar has the way back.
        back={
          <Link to="/feed" className="md:hidden">
            {t("nav.feed")}
          </Link>
        }
        className="mb-6"
      />
      <div className="space-y-4">
        <ConnectionsList />
        <AddFriend />
      </div>
    </>
  );
}

/** Your profile's link, to copy or send. */
function MyLink() {
  const { t } = useTranslation();
  const me = useMe();
  const url = `${location.origin}${import.meta.env.BASE_URL}users/${me.id}`;
  return (
    <div className="space-y-2">
      <CopyField value={url} label={t("me.copy")} onCopy={() => toast.success(t("friends.copied"))} />
      {/* The phone's share sheet, where the browser has one (over https). */}
      {"share" in navigator && (
        // Closing the sheet rejects: nothing to say.
        <Button className="w-full" onClick={() => void navigator.share({ url }).catch(() => {})}>
          <Share2 data-icon="inline-start" />
          {t("friends.share")}
        </Button>
      )}
    </div>
  );
}

/** Your link to send, or a friend's to look them up by (a bare id does too). */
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
      <MyLink />
      <FloatingInput label={t("friends.idLabel")} value={input} onChange={(e) => setInput(e.target.value)} spellCheck={false} autoComplete="off" />
      {result}
    </Section>
  );
}
