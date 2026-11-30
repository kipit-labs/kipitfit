import { useInfiniteQuery } from "@tanstack/react-query";
import { MessageCircle, Rss, SearchX, Trophy, UserPlus, Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { KudosButton, useConnections } from "@kipit-labs/social";

import { api, type LoggedWorkout, type Unit } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { formatWhen } from "@/lib/units";

import { Facts } from "@/features/history/History";
import { exerciseName } from "@/lib/exercises";

// A card lists this many exercises, then how many more.
const shownExercises = 3;

/** On phones, to the friends page (it was on Me) with how many requests wait there; from md the sidebar has it. */
function FriendsLink() {
  const { t } = useTranslation();
  const requests = useConnections().data?.incoming.length ?? 0;
  return (
    <Button size="sm" variant="outline" className="md:hidden" asChild>
      <Link to="/friends">
        <Users data-icon="inline-start" />
        {t("nav.friends")}
        {requests > 0 && <Badge>{requests}</Badge>}
      </Link>
    </Button>
  );
}

/** Friends' workouts, newest first, a page at a time. */
export function Feed() {
  const { t } = useTranslation();
  const { unit } = useMe();
  const feed = useInfiniteQuery({
    queryKey: ["feed"],
    queryFn: ({ pageParam }) => api.feed(pageParam),
    initialPageParam: "",
    getNextPageParam: (p) => p.next,
  });
  const workouts = feed.data?.pages.flatMap((p) => p.workouts) ?? [];
  return (
    <>
      <PageHeader title={t("nav.feed")} actions={<FriendsLink />} className="mb-6 flex-row items-end justify-between" />
      {feed.isPending ? (
        <Loading className="py-12" />
      ) : feed.isError ? (
        <EmptyState icon={SearchX} title={errorMessage(feed.error)} action={<Button onClick={() => feed.refetch()}>{t("common.retry")}</Button>} />
      ) : workouts.length === 0 ? (
        <EmptyState
          icon={Rss}
          title={t("feed.emptyTitle")}
          description={t("feed.emptyDescription")}
          action={
            <Button asChild>
              <Link to="/friends">
                <UserPlus data-icon="inline-start" />
                {t("feed.addFriends")}
              </Link>
            </Button>
          }
        />
      ) : (
        <ul className="space-y-3">
          {workouts.map((w) => (
            <li key={w.id}>
              <FeedCard workout={w} unit={unit} />
            </li>
          ))}
        </ul>
      )}
      {feed.hasNextPage && (
        <Button variant="outline" className="mt-4 w-full" loading={feed.isFetchingNextPage} onClick={() => feed.fetchNextPage()}>
          {t("history.more")}
        </Button>
      )}
    </>
  );
}

function FeedCard({ workout: w, unit }: { workout: LoggedWorkout; unit: Unit }) {
  const { t } = useTranslation();
  const more = w.exercises.length - shownExercises;
  return (
    <article className="overflow-hidden rounded-xl border bg-card">
      <Link to={`/workouts/${w.id}`} className="block p-4 transition-colors hover:bg-muted">
        {w.owner && (
          <div className="mb-3 flex items-center gap-2">
            <PersonAvatar person={w.owner} size="sm" aria-hidden />
            <span className="min-w-0 flex-1">
              <span className="block truncate text-sm font-medium">{w.owner.name || t("friends.noName")}</span>
              <span className="block text-xs text-muted-foreground">{formatWhen(w.startedAt)}</span>
            </span>
          </div>
        )}
        <div className="flex items-start justify-between gap-2">
          <p className="min-w-0 truncate font-medium">{w.title}</p>
          {w.records.length > 0 && (
            <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-record px-2 py-0.5 text-xs font-medium text-record-foreground">
              <Trophy className="size-3" aria-hidden />
              {t("history.records", { count: w.records.length })}
            </span>
          )}
        </div>
        <Facts workout={w} unit={unit} />
        <ul className="mt-2 space-y-0.5 text-sm text-muted-foreground">
          {w.exercises.slice(0, shownExercises).map((e, i) => (
            <li key={i} className="truncate">
              {t("history.exerciseSets", { count: e.sets.length, name: exerciseName(e.exercise) })}
            </li>
          ))}
          {more > 0 && <li>{t("feed.moreExercises", { count: more })}</li>}
        </ul>
      </Link>
      <div className="flex items-center gap-1 border-t px-2 py-1">
        <KudosButton path={`/api/workouts/${w.id}`} kudos={w.kudos} kudoed={w.kudoed} />
        <Button variant="ghost" size="sm" asChild>
          <Link to={`/workouts/${w.id}#comments`} aria-label={t("interactions.commentCount", { count: w.comments })}>
            <MessageCircle data-icon="inline-start" />
            <span className="tabular-nums">{w.comments}</span>
          </Link>
        </Button>
      </div>
    </article>
  );
}
