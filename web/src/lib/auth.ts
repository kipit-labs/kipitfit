import { useQuery } from "@tanstack/react-query";

import { api, type User } from "./api";

/** The sign-in state with kipitfit's own fields; the accounts package reads the same query. */
export const authQuery = { queryKey: ["auth"], queryFn: api.authState, staleTime: Infinity } as const;

/** Pages only for the signed out: App shows them instead of the router's. */
export const signedOutPaths = ["/login", "/register", "/forgot-password", "/link-account"];

/** Where a link emailed before the accounts package (/reset?token=, /invite?token=) opens now: its pages read the token
 * after #. null for any other address. */
export function movedLink(pathname: string, search: string): string | null {
  const token = new URLSearchParams(search).get("token");
  const to = pathname === "/reset" ? "/reset-password" : pathname === "/invite" ? "/invite" : null;
  return token && to ? `${to}#token=${encodeURIComponent(token)}` : null;
}

/** Who reads a public page while signed out: no id, the default unit. */
const guest: User = {
  id: "",
  email: "",
  name: "",
  groups: [],
  language: "",
  mfa: false,
  unit: "kg",
  visibility: "friends",
  visibilityFrom: "kipitid",
  plates: null,
  pushMuted: null,
  suggestOff: false,
  createdAt: "",
};

/** The signed-in user, or a guest with no id on the public pages. */
export function useMe(): User {
  return useQuery(authQuery).data?.user ?? guest;
}

/** Whether someone is signed in: false on the public pages. */
export function useSignedIn(): boolean {
  return !!useQuery(authQuery).data?.user;
}
