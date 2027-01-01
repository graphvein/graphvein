import { initTRPC, TRPCError } from "@trpc/server";
import { getServerSession } from "next-auth";

export const createContext = async (opts: any) => {
  const session = await getServerSession(opts.req, opts.res, {});
  return { session };
};
const t = initTRPC.context<typeof createContext>().create();
const requireUser = t.middleware(({ ctx, next }) => {
  if (!ctx.session) throw new TRPCError({ code: "UNAUTHORIZED" });
  return next();
});
const countVisits = t.middleware(({ next }) => next());

export const router = t.router;
export const openProcedure = t.procedure.use(countVisits);
export const userProcedure = t.procedure.use(requireUser);
