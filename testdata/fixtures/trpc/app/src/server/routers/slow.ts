import { createRouter, publicProcedure } from "../trpc";

export const slowRouter = createRouter({
  run: publicProcedure.mutation(() => "done"),
});
