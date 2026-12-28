import { initTRPC } from "@trpc/server";

const t = initTRPC.create();

export const betaRouter = t.router({
  group: { item: t.procedure.query(() => 1) },
});
