import { router, tracedProcedure, userProcedure } from "./trpc";

export const appRouter = router({
  none: router({ ping: tracedProcedure.query(() => "pong") }),
  seen: router({ secret: userProcedure.query(() => "only for users") }),
});
export type AppRouter = typeof appRouter;
