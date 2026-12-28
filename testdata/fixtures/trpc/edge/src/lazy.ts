import { lazy } from "@trpc/server";

import { t } from "./trpc";

// The module exports two routers: tRPC throws on the first call (TR-K5).
export const lazyRouter = t.router({
  two: lazy(() => import("./lazy-two") as never),
  item: t.procedure.query(() => 1),
});

export type LazyRouter = typeof lazyRouter;
