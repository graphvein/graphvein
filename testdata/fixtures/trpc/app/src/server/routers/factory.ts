import { createRouter, publicProcedure } from "../trpc";

// A function that returns one router (TR-K6).
export function createStatsRouter(prefix: string) {
  return createRouter({
    total: publicProcedure.query(() => prefix.length),
  });
}
