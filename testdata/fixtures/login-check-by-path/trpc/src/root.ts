import { openProcedure, router, userProcedure } from "./trpc";

const policies = (procedure: typeof openProcedure) =>
  router({
    list: procedure.query(() => []),
    remove: procedure.mutation(() => true),
  });

export const appRouter = router({
  seen: policies(userProcedure as any),
  none: policies(openProcedure),
});
