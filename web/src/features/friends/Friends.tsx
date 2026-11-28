import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Section } from "@kipit-labs/kipitidy/section";
import { Skeleton } from "@kipit-labs/kipitidy/skeleton";

import { api, ApiError, type Person } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { friendsQuery } from "@/lib/friends";

import { Back } from "@/features/history/History";
import { PageTitle } from "@/features/layout/Layout";
import { FriendActions, PersonRow } from "@/features/friends/People";

// A user id is a ULID: in a pasted profile link or on its own.
const idPattern = /[0-9A-HJKMNP-TV-Z]{26}/i;

/** Your link to share, a friend's to paste, and your friends and requests. */
export function Friends() {
  const { t } = useTranslation();
  const friends = useQuery(friendsQuery);
  const c = friends.data;
  return (
    <>
      <Back to="/me" label={t("nav.me")} />
      <PageTitle>{t("friends.title")}</PageTitle>
      <div className="space-y-4">
        <MyLink />
        <AddFriend />
        {friends.isPending ? (
          <Loading className="py-6" />
        ) : friends.isError ? (
          <p role="alert" className="text-sm text-destructive">
            {errorMessage(friends.error)}
          </p>
        ) : (
          <>
            {c!.incoming.length > 0 && <People title={t("friends.requests")} people={c!.incoming} relation="incoming" />}
            <People title={t("friends.count", { count: c!.friends.length })} people={c!.friends} relation="friends" empty={t("friends.none")} />
            {c!.outgoing.length > 0 && <People title={t("friends.sent")} people={c!.outgoing} relation="outgoing" />}
          </>
        )}
      </div>
    </>
  );
}

function People({ title, people, relation, empty }: { title: string; people: Person[]; relation: "incoming" | "friends" | "outgoing"; empty?: string }) {
  return (
    <Section title={title}>
      {people.length === 0 ? (
        <p className="text-sm text-muted-foreground">{empty}</p>
      ) : (
        <ul aria-label={title}>
          {people.map((p) => (
            <PersonRow key={p.id} person={p}>
              {relation !== "friends" && <FriendActions person={p} relation={relation} />}
            </PersonRow>
          ))}
        </ul>
      )}
    </Section>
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
  const [input, setInput] = useState("");
  const id = input.match(idPattern)?.[0].toUpperCase();
  const own = id === me.id;
  const profile = useQuery({ queryKey: ["users", id], queryFn: () => api.profile(id!), enabled: !!id && !own, retry: false });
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
      <ul>
        <PersonRow person={profile.data.user}>
          <FriendActions person={profile.data.user} relation={profile.data.relation} />
        </PersonRow>
      </ul>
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
