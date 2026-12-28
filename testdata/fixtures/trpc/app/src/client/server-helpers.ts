import { createServerSideHelpers } from "@trpc/react-query/server";
import { createHydrationHelpers } from "@trpc/react-query/rsc";
import { QueryClient } from "@tanstack/react-query";

import { appRouter, createCaller, type AppRouter } from "../server/root";

export async function pageProps() {
  const helpers = createServerSideHelpers({ router: appRouter, ctx: { user: null } });
  await helpers.post.all.prefetch();
  await helpers.user.guest.fetch();
  return helpers.dehydrate();
}

const caller = createCaller({ user: null });
export const { trpc: rsc } = createHydrationHelpers<AppRouter>(caller, () => new QueryClient());

export async function page() {
  await rsc.post.byId({ id: "1" });
  void rsc.post.all.prefetch();
}
