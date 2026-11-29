import { useMutation, useQueryClient } from "@tanstack/react-query";

import type { AuthState, User } from "@/lib/api";
import { authQuery } from "@/lib/auth";

/** A credentials form: signs in with what mutationFn returns. */
export function useSignIn<T>(mutationFn: (v: T) => Promise<User>) {
  const qc = useQueryClient();
  return useMutation({
    meta: { error: false },
    mutationFn,
    onSuccess: (user) => qc.setQueryData(authQuery.queryKey, (old?: AuthState) => ({ registrationOpen: false, ...old, setupRequired: false, user })),
  });
}
