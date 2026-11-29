import { useQuery } from "@tanstack/react-query";

import { api, type User } from "./api";

export const authQuery = { queryKey: ["auth"], queryFn: api.authState, staleTime: Infinity } as const;

/** Who reads a public page while signed out: no id, the default unit. */
const guest: User = { id: "", email: "", name: "", isAdmin: false, language: "", unit: "kg", visibility: "friends", plates: null, pushMuted: null, createdAt: "" };

/** The signed-in user, or a guest with no id on the public pages. */
export function useMe(): User {
  return useQuery(authQuery).data?.user ?? guest;
}

/** Whether someone is signed in: false on the public pages. */
export function useSignedIn(): boolean {
  return !!useQuery(authQuery).data?.user;
}
