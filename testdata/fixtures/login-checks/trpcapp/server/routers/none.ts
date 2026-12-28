import { createTRPCRouter, greetedProcedure, limitedProcedure, publicProcedure } from "@/server/trpc";

export const noneRouter = createTRPCRouter({
  open: publicProcedure.query(({ ctx }) => ctx.db.list()),
  // It reads the login and lets everyone through.
  greeting: greetedProcedure.query(({ ctx }) => `Hello ${ctx.name}`),
  limited: limitedProcedure.query(() => "ok"),
});
