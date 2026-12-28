import { initTRPC } from "@trpc/server";

const t = initTRPC.create();

export const appRouter = t.router({
  greet: t.procedure.query(() => "hi"),
});

export type AppRouter = typeof appRouter;
