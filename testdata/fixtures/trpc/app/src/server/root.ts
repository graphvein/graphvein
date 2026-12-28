import { lazy } from "@trpc/server";

import { createCallerFactory, createRouter, mergeRouters, publicProcedure } from "./trpc";
import { postRouter } from "./routers/post";
import userRouter from "./routers/user";
import { createStatsRouter } from "./routers/factory";
import { tagRouter } from "./routers/tag";

const baseRouter = createRouter({
  ping: publicProcedure.query(() => "pong"),
});

const contentRouter = createRouter({
  post: postRouter,
  // The same router at a second path: one procedure, two paths.
  article: postRouter,
  user: userRouter,
  tag: tagRouter,
  stats: createStatsRouter("s"),
  // Loaded on the first call (TR-K5).
  reports: lazy(() => import("./routers/reports").then((m) => m.reportsRouter)),
  slow: lazy(() => import("./routers/slow")),
});

export const appRouter = mergeRouters(baseRouter, contentRouter);

export type AppRouter = typeof appRouter;

export const createCaller = createCallerFactory(appRouter);
