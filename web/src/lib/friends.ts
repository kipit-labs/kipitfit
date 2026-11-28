import { api } from "./api";

export const friendsQuery = { queryKey: ["friends"], queryFn: api.friends } as const;
