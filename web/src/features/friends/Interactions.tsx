import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { MessageCircle, ThumbsUp, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingTextarea } from "@kipit-labs/kipitidy/floating-textarea";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Section } from "@kipit-labs/kipitidy/section";
import { cn } from "cn";

import { api, type LoggedWorkout } from "@/lib/api";
import { useMe, useSignedIn } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { formatWhen } from "@/lib/units";

import { PersonAvatar } from "@/features/friends/People";

/** Refetches what shows a workout's kudos and comments. */
function useRefresh(id: string) {
  const qc = useQueryClient();
  return () => {
    void qc.invalidateQueries({ queryKey: ["workouts", id] });
    void qc.invalidateQueries({ queryKey: ["feed"] });
    void qc.invalidateQueries({ queryKey: ["users"] });
  };
}

/** Kudos on a workout: the count, pressed when the viewer gave some. */
export function KudosButton({ workout: w }: { workout: LoggedWorkout }) {
  const { t } = useTranslation();
  const signedIn = useSignedIn();
  const refresh = useRefresh(w.id);
  const toggle = useMutation({
    meta: { error: t("interactions.kudosFailed") },
    mutationFn: () => (w.kudoed ? api.takeKudos(w.id) : api.giveKudos(w.id)),
    onSuccess: refresh,
  });
  return (
    <Button
      variant="ghost"
      size="sm"
      aria-pressed={w.kudoed}
      aria-label={t("interactions.kudos", { count: w.kudos })}
      loading={toggle.isPending}
      disabled={!signedIn}
      onClick={() => toggle.mutate()}
      className={cn(w.kudoed && "text-primary")}
    >
      <ThumbsUp data-icon="inline-start" />
      <span className="tabular-nums">{w.kudos}</span>
    </Button>
  );
}

/** Under a feed card: kudos, and how many comments with a link to them. */
export function InteractionBar({ workout: w }: { workout: LoggedWorkout }) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-1 border-t px-2 py-1">
      <KudosButton workout={w} />
      <Button variant="ghost" size="sm" asChild>
        <Link to={`/workouts/${w.id}#comments`} aria-label={t("interactions.commentCount", { count: w.comments })}>
          <MessageCircle data-icon="inline-start" />
          <span className="tabular-nums">{w.comments}</span>
        </Link>
      </Button>
    </div>
  );
}

/** A workout's comments, oldest first, and a box to add one. */
export function Comments({ workout: w }: { workout: LoggedWorkout }) {
  const { t } = useTranslation();
  const me = useMe();
  const signedIn = useSignedIn();
  const refresh = useRefresh(w.id);
  const [body, setBody] = useState("");
  const comments = useQuery({ queryKey: ["workouts", w.id, "comments"], queryFn: () => api.comments(w.id) });
  const post = useMutation({
    meta: { error: false },
    mutationFn: () => api.postComment(w.id, body),
    onSuccess: () => {
      setBody("");
      refresh();
    },
  });
  const remove = useMutation({
    meta: { error: t("interactions.deleteFailed") },
    mutationFn: (commentId: string) => api.deleteComment(w.id, commentId),
    onSuccess: refresh,
  });
  const mine = !w.owner;
  // A feed card's comment link lands here: scroll once the page has drawn.
  useEffect(() => {
    if (location.hash === "#comments") document.getElementById("comments")?.scrollIntoView();
  }, []);
  return (
    <Section id="comments" title={t("interactions.comments")}>
      {comments.isPending ? (
        <Loading className="py-4" />
      ) : comments.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(comments.error)}
        </p>
      ) : comments.data.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("interactions.none")}</p>
      ) : (
        <ul className="space-y-3" aria-label={t("interactions.comments")}>
          {comments.data.map((c) => (
            <li key={c.id} className="flex gap-3">
              <PersonAvatar person={c.author} size="sm" />
              <div className="min-w-0 flex-1">
                <p className="text-sm">
                  <Link to={`/users/${c.author.id}`} className="font-medium underline-offset-4 hover:underline">
                    {c.author.name || t("friends.noName")}
                  </Link>{" "}
                  <span className="text-xs text-muted-foreground">{formatWhen(c.createdAt)}</span>
                </p>
                <p className="text-sm break-words whitespace-pre-line">{c.body}</p>
              </div>
              {(mine || c.author.id === me.id) && (
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t("interactions.delete")}
                  title={t("interactions.delete")}
                  loading={remove.isPending && remove.variables === c.id}
                  onClick={() => remove.mutate(c.id)}
                >
                  <Trash2 />
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {signedIn ? (
        <form
          className="space-y-2"
          onSubmit={(e) => {
            e.preventDefault();
            post.mutate();
          }}
        >
          <FloatingTextarea label={t("interactions.add")} maxLength={1000} value={body} onChange={(e) => setBody(e.target.value)} />
          {post.error && (
            <p role="alert" className="text-sm text-destructive">
              {errorMessage(post.error)}
            </p>
          )}
          <Button type="submit" size="sm" loading={post.isPending} disabled={!body.trim()}>
            {t("interactions.post")}
          </Button>
        </form>
      ) : (
        <Link to="/" state={{ from: `/workouts/${w.id}` }} className="block text-sm font-medium underline underline-offset-4">
          {t("interactions.signIn")}
        </Link>
      )}
    </Section>
  );
}
