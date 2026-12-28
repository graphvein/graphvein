import { initTRPC, TRPCError } from "@trpc/server";
import type { CreateNextContextOptions } from "@trpc/server/adapters/next";
import { getServerSession } from "next-auth";

const createInnerContext = (opts) => ({ session: opts.session, res: opts.res });

export const createContext = async ({ req, res }: CreateNextContextOptions) => {
  const session = await getServerSession(req, res, {});
  return createInnerContext({ session, res });
};

const t = initTRPC.context<typeof createContext>().create();
export const router = t.router;

const isAuthed = t.middleware(({ next, ctx }) => {
  if (!ctx.session || !ctx.session.user) {
    throw new TRPCError({ code: "UNAUTHORIZED" });
  }
  return next({ ctx: { session: ctx.session } });
});

const hasPlan = t.middleware(({ next, ctx }) => {
  if (ctx.session.user.plan === "free") {
    throw new TRPCError({ code: "FORBIDDEN" });
  }
  return next();
});

export const open = t.procedure;
export const signedIn = t.procedure.use(isAuthed);
export const paying = t.procedure.use(isAuthed.unstable_pipe(hasPlan));
