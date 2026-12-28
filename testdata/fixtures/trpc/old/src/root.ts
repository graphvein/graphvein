import { lazy } from "@trpc/server";

import { t } from "./trpc";

export const inner = t.router({
  slow: lazy(() => import("./slow")),
  item: t.procedure.query(() => 1),
});

// Before 11.22 a router drops the lazy routers of the routers it mounts or
// merges (TR-K5): nested.slow and merged.slow do not exist, top does.
export const oldRouter = t.router({
  top: lazy(() => import("./slow")),
  nested: inner,
  outer: lazy(() => import("./outer").then((m) => m.outerRouter)),
});

export const oldMerged = t.mergeRouters(inner, t.router({ other: t.procedure.query(() => 2) }));

export type OldRouter = typeof oldRouter;
export type OldMerged = typeof oldMerged;
