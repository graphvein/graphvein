import { createRouter, publicProcedure } from "../trpc";

export const reportsRouter = createRouter({
  daily: publicProcedure.query(() => "daily"),
});

export const unusedRouter = createRouter({
  never: publicProcedure.query(() => "never"),
});
