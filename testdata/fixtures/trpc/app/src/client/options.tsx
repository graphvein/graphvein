import { useMutation, useQuery } from "@tanstack/react-query";
import { QueryClient } from "@tanstack/react-query";
import { createTRPCContext, createTRPCOptionsProxy } from "@trpc/tanstack-react-query";

import type { AppRouter } from "../server/root";
import { appRouter } from "../server/root";
import { client } from "./vanilla";

export const { TRPCProvider, useTRPC, useTRPCClient } = createTRPCContext<AppRouter>();

const queryClient = new QueryClient();

// The router itself is passed (TR-C7).
export const serverProxy = createTRPCOptionsProxy({
  router: appRouter,
  ctx: { user: null },
  queryClient,
});

export const browserProxy = createTRPCOptionsProxy<AppRouter>({ client, queryClient });

export function Panel() {
  const trpc = useTRPC();
  const direct = useTRPCClient();
  const all = useQuery(trpc.post.all.queryOptions());
  const create = useMutation(trpc.post.create.mutationOptions());
  // A key only names the cache.
  void queryClient.invalidateQueries({ queryKey: trpc.post.all.queryKey() });
  void direct.ping.query();
  return <p>{all.status} {create.status}</p>;
}

export async function prefetch() {
  await queryClient.prefetchQuery(serverProxy.user.guest.queryOptions());
  await queryClient.prefetchQuery(browserProxy.ping.queryOptions());
}

// Only the key of the options is read: nothing runs (TR-C2).
export function keyOf() {
  return serverProxy.post.count.queryOptions().queryKey;
}
