import { TRPCError } from "@trpc/server";
import { report } from "./report";
import { router, openProcedure, userProcedure } from "./trpc";
import { audited, guarded, named } from "./audited";

const list = (procedure: any) => router({ list: procedure.query(() => []) });
const same = (procedure: any) => router({ list: procedure.query(() => []) });
const strict = process.env.STRICT;
const either = strict ? openProcedure : userProcedure;

export const appRouter = router({
  seen: router({
    audited: audited(userProcedure, () => []),
    named: named(userProcedure, () => []),
    guarded: guarded(openProcedure, () => []),
    own: named(openProcedure, ({ ctx }: any) => {
      if (!ctx.session) throw new TRPCError({ code: "FORBIDDEN" });
      return [];
    }),
    first: same(userProcedure),
    second: same(userProcedure),
  }),
  none: router({
    audited: audited(openProcedure, () => []),
    named: named(openProcedure, () => []),
  }),
  unknown: router({
    // One line of the source makes a procedure for users and an open one.
    closed: list(userProcedure),
    open: list(openProcedure),
    either: either.query(() => []),
    // report isn't read, and it gets what holds the login.
    handedOn: openProcedure.query(({ ctx, input }) => report.write({ ctx, input })),
  }),
});
export type AppRouter = typeof appRouter;
