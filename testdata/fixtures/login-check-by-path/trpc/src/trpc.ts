import { initTRPC, TRPCError } from "@trpc/server";
import { getServerSession } from "next-auth";

export const createContext = async (opts: any) => ({ session: await getServerSession(opts.req, opts.res, {}) });
const t = initTRPC.context<typeof createContext>().create();
export const router = t.router;
export const openProcedure = t.procedure;
export const userProcedure = t.procedure.use(({ ctx, next }) => {
  if (!ctx.session) throw new TRPCError({ code: "UNAUTHORIZED" });
  return next();
});
