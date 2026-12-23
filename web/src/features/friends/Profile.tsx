import { useInfiniteQuery } from "@tanstack/react-query";
import { CalendarCheck, Dumbbell, MessageCircle, SearchX, ThumbsUp } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useParams } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { StatCard } from "@kipit-labs/kipitidy/stat-card";
import { ProfileHeader, useProfile } from "@kipit-labs/social";

import { api, type LoggedWorkout } from "@/lib/api";
import { useMe, useSignedIn } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";

import { FeedCard } from "@/features/feed/Feed";
import { Back } from "@/features/history/History";

/** A user's page: who they are to you, and the workouts they let you see. */
export function Profile() {
  const { t } = useTranslation();
  const { id = "" } = useParams();
  const signedIn = useSignedIn();
  const profile = useProfile(id);
  usePageTitle(profile.isError ? "" : profile.data?.user.name);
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
    return (
      <EmptyState icon={SearchX} title={errorMessage(list.error)} action={<Button onClick={() => list.refetch()}>{t("common.retry")}</Button>} />
    );
  if (workouts.length === 0) return <EmptyState icon={Dumbbell} title={t("profile.emptyTitle")} />;
  return (
    <section aria-label={t("profile.workouts")}>
      <Stats workouts={workouts} more={list.hasNextPage} />
      <h2 className="mb-2 text-sm font-medium">{t("profile.workouts")}</h2>
      <ul className="space-y-3">
        {workouts.map((w) => (
          <li key={w.id}>
            <FeedCard workout={w} unit={unit} byline={false} />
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

/**
 * From lg, the profile's numbers across: workouts, kudos and comments on them.
 * shortcut: sums the pages loaded so far ("20+" when there are more); count on the server once profiles show totals.
 */
function Stats({ workouts, more }: { workouts: LoggedWorkout[]; more: boolean }) {
  const { t } = useTranslation();
  const sum = (f: (w: LoggedWorkout) => number) => `${workouts.reduce((n, w) => n + f(w), 0)}${more ? "+" : ""}`;
  return (
    <div className="mb-6 hidden grid-cols-3 gap-4 lg:grid">
      <StatCard icon={CalendarCheck} label={t("progress.workouts")} value={sum(() => 1)} />
      <StatCard icon={ThumbsUp} label={t("profile.kudos")} value={sum((w) => w.kudos)} />
      <StatCard icon={MessageCircle} label={t("profile.comments")} value={sum((w) => w.comments)} />
    </div>
  );
}
