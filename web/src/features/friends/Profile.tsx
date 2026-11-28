import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Dumbbell, SearchX } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useParams } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";

import { api, type Profile as ProfileData } from "@/lib/api";
import { useMe, useSignedIn } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";

import { Back, WorkoutCard } from "@/features/history/History";
import { PageTitle } from "@/features/layout/Layout";
import { FriendActions, PersonAvatar } from "@/features/friends/People";

/** A user's page: who they are to you, and the workouts they let you see. */
export function Profile() {
  const { t } = useTranslation();
  const { id = "" } = useParams();
  const signedIn = useSignedIn();
  const profile = useQuery({ queryKey: ["users", id], queryFn: () => api.profile(id) });
  if (profile.isPending) return <Loading className="py-12" />;
  if (profile.isError)
    return (
      <>
        {signedIn && <Back to="/friends" label={t("friends.title")} />}
        <EmptyState icon={SearchX} title={errorMessage(profile.error)} />
      </>
    );
  const p = profile.data;
  return (
    <>
      {signedIn && <Back to="/friends" label={t("friends.title")} />}
      <div className="mb-6 flex items-center gap-3">
        <PersonAvatar person={p.user} size="lg" />
        <PageTitle className="mb-0 min-w-0 flex-1 truncate">{p.user.name || t("friends.noName")}</PageTitle>
      </div>
      {signedIn && (
        <div className="mb-6">
          {p.relation === "self" ? (
            <p className="text-sm text-muted-foreground">{t("friends.you")}</p>
          ) : (
            <FriendActions person={p.user} relation={p.relation} size="default" />
          )}
        </div>
      )}
      <Workouts profile={p} />
    </>
  );
}

function Workouts({ profile: p }: { profile: ProfileData }) {
  const { t } = useTranslation();
  const { unit } = useMe();
  const list = useInfiniteQuery({
    queryKey: ["users", p.user.id, "workouts"],
    queryFn: ({ pageParam }) => api.userWorkouts(p.user.id, pageParam),
    initialPageParam: "",
    getNextPageParam: (pg) => pg.next,
  });
  const workouts = list.data?.pages.flatMap((pg) => pg.workouts) ?? [];
  if (list.isPending) return <Loading className="py-12" />;
  if (list.isError)
    return <EmptyState icon={SearchX} title={errorMessage(list.error)} action={<Button onClick={() => list.refetch()}>{t("common.retry")}</Button>} />;
  if (workouts.length === 0)
    return (
      <EmptyState
        icon={Dumbbell}
        title={t("profile.emptyTitle")}
        description={p.canView ? undefined : t(`profile.hidden_${p.visibility}`, { name: p.user.name })}
      />
    );
  return (
    <section aria-label={t("profile.workouts")}>
      <h2 className="mb-2 text-sm font-medium">{t("profile.workouts")}</h2>
      <ul className="space-y-2">
        {workouts.map((w) => (
          <li key={w.id}>
            <WorkoutCard workout={w} unit={unit} />
          </li>
        ))}
      </ul>
      {list.hasNextPage && (
        <Button variant="outline" className="mt-4 w-full" loading={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>
          {t("history.more")}
        </Button>
      )}
    </section>
  );
}
