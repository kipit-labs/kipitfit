import { useInfiniteQuery } from "@tanstack/react-query";
import { Dumbbell, SearchX } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useParams } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { ProfileHeader, useProfile } from "@kipit-labs/social";

import { api } from "@/lib/api";
import { useMe, useSignedIn } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";

import { Back, WorkoutCard } from "@/features/history/History";

/** A user's page: who they are to you, and the workouts they let you see. */
export function Profile() {
  const { t } = useTranslation();
  const { id = "" } = useParams();
  const signedIn = useSignedIn();
  const profile = useProfile(id);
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
      <div className="mb-6">
        {/* The page's title; it says why the workouts don't show when they don't. */}
        <ProfileHeader profile={p} headingLevel={1} />
      </div>
      <Workouts userId={p.user.id} />
    </>
  );
}

function Workouts({ userId }: { userId: string }) {
  const { t } = useTranslation();
  const { unit } = useMe();
  const list = useInfiniteQuery({
    queryKey: ["users", userId, "workouts"],
    queryFn: ({ pageParam }) => api.userWorkouts(userId, pageParam),
    initialPageParam: "",
    getNextPageParam: (pg) => pg.next,
  });
  const workouts = list.data?.pages.flatMap((pg) => pg.workouts) ?? [];
  if (list.isPending) return <Loading className="py-12" />;
  if (list.isError)
    return <EmptyState icon={SearchX} title={errorMessage(list.error)} action={<Button onClick={() => list.refetch()}>{t("common.retry")}</Button>} />;
  if (workouts.length === 0)
    return <EmptyState icon={Dumbbell} title={t("profile.emptyTitle")} />;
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
