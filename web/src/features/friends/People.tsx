import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Check, UserMinus, UserPlus, X } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Avatar, AvatarFallback } from "@kipit-labs/kipitidy/avatar";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";

import { api, type Person, type Relation } from "@/lib/api";

export function PersonAvatar({ person, size }: { person: Person; size?: "sm" | "default" | "lg" }) {
  return (
    <Avatar size={size} aria-hidden>
      <AvatarFallback>{(person.name.trim()[0] ?? "?").toUpperCase()}</AvatarFallback>
    </Avatar>
  );
}

/** A user with a link to their profile, and what can be done about them. */
export function PersonRow({ person, children }: { person: Person; children?: ReactNode }) {
  const { t } = useTranslation();
  return (
    <li className="flex items-center gap-3 py-1.5">
      <Link to={`/users/${person.id}`} className="flex min-w-0 flex-1 items-center gap-3">
        <PersonAvatar person={person} size="sm" />
        <span className="truncate font-medium">{person.name || t("friends.noName")}</span>
      </Link>
      {children}
    </li>
  );
}

/** Sends, accepts, cancels or declines a friend request, or unfriends, refreshing what shows friendships. */
function useFriendship(id: string) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const done = () => {
    void qc.invalidateQueries({ queryKey: ["friends"] });
    void qc.invalidateQueries({ queryKey: ["users", id] });
    void qc.invalidateQueries({ queryKey: ["feed"] });
  };
  const add = useMutation({ meta: { error: t("friends.failed") }, mutationFn: () => api.addFriend(id), onSuccess: done });
  const remove = useMutation({ meta: { error: t("friends.failed") }, mutationFn: () => api.removeFriend(id), onSuccess: done });
  return { add, remove };
}

/** The buttons for a user, by how the viewer relates to them. */
export function FriendActions({ person, relation, size = "sm" }: { person: Person; relation: Relation; size?: "sm" | "default" }) {
  const { t } = useTranslation();
  const { add, remove } = useFriendship(person.id);
  switch (relation) {
    case "none":
      return (
        <Button size={size} loading={add.isPending} onClick={() => add.mutate()}>
          <UserPlus data-icon="inline-start" />
          {t("friends.add")}
        </Button>
      );
    case "incoming":
      return (
        <span className="flex gap-2">
          <Button size={size} loading={add.isPending} onClick={() => add.mutate()}>
            <Check data-icon="inline-start" />
            {t("friends.accept")}
          </Button>
          <Button size={size} variant="outline" loading={remove.isPending} onClick={() => remove.mutate()}>
            {t("friends.decline")}
          </Button>
        </span>
      );
    case "outgoing":
      return (
        <Button size={size} variant="outline" loading={remove.isPending} onClick={() => remove.mutate()}>
          <X data-icon="inline-start" />
          {t("friends.cancel")}
        </Button>
      );
    case "friends":
      return (
        <ConfirmDialog
          trigger={
            <Button size={size} variant="outline" loading={remove.isPending}>
              <UserMinus data-icon="inline-start" />
              {t("friends.unfriend")}
            </Button>
          }
          title={t("friends.unfriendTitle", { name: person.name })}
          description={t("friends.unfriendDescription")}
          confirmLabel={t("friends.unfriend")}
          cancelLabel={t("common.cancel")}
          destructive
          onConfirm={() => remove.mutate()}
        />
      );
    default:
      return null;
  }
}
