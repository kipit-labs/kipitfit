import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { CalendarCheck, Dumbbell, MessageCircle, Rss, SearchX, Timer, Trophy, UserPlus, Users } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { PersonAvatar } from "@kipit-labs/kipitidy/person-avatar";
import { Section } from "@kipit-labs/kipitidy/section";
import { KudosButton, useConnections, usePicture } from "@kipit-labs/social";

import { api, type LoggedWorkout, type Unit } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { useLg } from "@/lib/media";
import { dayKey, metricText, statsFrom, weeks, type Metric } from "@/lib/stats";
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

/** Friends' workouts, newest first, a page at a time; from lg, your week and your friends beside them. */
export function Feed() {
  const { t } = useTranslation();
  const { unit } = useMe();
  const lg = useLg();
  const feed = useInfiniteQuery({
    queryKey: ["feed"],
    queryFn: ({ pageParam }) => api.feed(pageParam),
    initialPageParam: "",
    getNextPageParam: (p) => p.next,
  });
  const workouts = feed.data?.pages.flatMap((p) => p.workouts) ?? [];
  const list = (
    <>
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
  return (
    <>
      <PageHeader title={t("nav.feed")} actions={<FriendsLink />} className="mb-6 flex-row items-end justify-between" />
      {lg ? (
        <div className="grid grid-cols-[minmax(0,40rem)_18rem] items-start justify-between gap-8">
          <div className="min-w-0">{list}</div>
          <aside aria-label={t("feed.aside")} className="sticky top-6 space-y-4">
            <Week />
            <Friends />
          </aside>
        </div>
      ) : (
        list
      )}
    </>
  );
}

/** Your own week, the Stats page's first card in short. */
function Week() {
  const { t } = useTranslation();
  const { unit } = useMe();
  const [now] = useState(() => new Date());
  // The Stats page's query: the same cache.
  const stats = useQuery({ queryKey: ["progress", "stats", dayKey(now)], queryFn: () => api.stats(statsFrom(now)) });
  if (!stats.data) return null;
  const [week] = weeks(stats.data, now, 1);
  const facts: [Metric, typeof Dumbbell, string][] = [
    ["workouts", CalendarCheck, t("progress.workouts")],
    ["durationS", Timer, t("live.duration")],
    ["volumeG", Dumbbell, t("live.volume")],
  ];
  return (
    <Section
      title={
        <Link to="/progress" className="underline-offset-4 hover:underline">
          {t("progress.thisWeek")}
        </Link>
      }
    >
      <dl className="space-y-2 text-sm">
        {facts.map(([m, Icon, label]) => (
          <div key={m} className="flex items-center gap-2">
            <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
            <dt className="flex-1 text-muted-foreground">{label}</dt>
            <dd className="font-medium tabular-nums">{metricText(m, week, unit)}</dd>
          </div>
        ))}
      </dl>
    </Section>
  );
}

// The side column names this many friends, then links to them all.
const shownFriends = 8;

/** Your friends, a link each to their profile, and the requests waiting. */
function Friends() {
  const { t } = useTranslation();
  const picture = usePicture();
  const connections = useConnections().data;
  if (!connections) return null;
  const { friends, incoming } = connections;
  return (
    <Section
      title={t("nav.friends")}
      actions={
        <Button variant="ghost" size="sm" asChild>
          <Link to="/friends">{t("feed.allFriends")}</Link>
        </Button>
      }
    >
      {incoming.length > 0 && (
        <Link to="/friends" className="flex items-center gap-2 text-sm font-medium text-primary underline-offset-4 hover:underline">
          <Badge>{incoming.length}</Badge>
          {t("friends.requestCount", { count: incoming.length })}
        </Link>
      )}
      {friends.length === 0 ? (
        <Button variant="outline" size="sm" className="w-full" asChild>
          <Link to="/friends">
            <UserPlus data-icon="inline-start" />
            {t("feed.addFriends")}
          </Link>
        </Button>
      ) : (
        <ul className="-mx-2 space-y-0.5">
          {friends.slice(0, shownFriends).map((f) => (
            <li key={f.id}>
              <Link to={`/users/${f.id}`} className="flex items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-muted">
                <PersonAvatar person={f} src={picture(f)} size="sm" aria-hidden />
                <span className="min-w-0 truncate">{f.name || t("friends.noName")}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

/** A workout in a list, with its kudos and comments; `byline` names its owner, off on their own profile. */
export function FeedCard({ workout: w, unit, byline = true }: { workout: LoggedWorkout; unit: Unit; byline?: boolean }) {
  const { t } = useTranslation();
  const picture = usePicture();
  const more = w.exercises.length - shownExercises;
  return (
    <article className="overflow-hidden rounded-xl border bg-card">
      <Link to={`/workouts/${w.id}`} className="block p-4 transition-colors hover:bg-muted">
        {w.owner && byline && (
          <div className="mb-3 flex items-center gap-2">
            <PersonAvatar person={w.owner} src={picture(w.owner)} size="sm" aria-hidden />
            <span className="min-w-0 flex-1">
              <span className="block truncate text-sm font-medium">{w.owner.name || t("friends.noName")}</span>
              <span className="block text-xs text-muted-foreground">{formatWhen(w.startedAt)}</span>
            </span>
          </div>
        )}
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <p className="truncate font-medium">{w.title}</p>
            {!byline && <p className="text-xs text-muted-foreground">{formatWhen(w.startedAt)}</p>}
          </div>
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
