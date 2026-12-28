import { initTRPC } from "@trpc/server";

export interface Context {
  user: string | null;
}

const t = initTRPC.context<Context>().meta<{ note?: string }>().create();

export const createRouter = t.router;
export const mergeRouters = t.mergeRouters;
export const createCallerFactory = t.createCallerFactory;
export const publicProcedure = t.procedure;
export const protectedProcedure = t.procedure.use(({ ctx, next }) => {
  if (!ctx.user) throw new Error("signed out");
  return next({ ctx: { user: ctx.user } });
});

// A factory of builders (TR-K6).
export const withRole = (role: string) =>
  protectedProcedure.use(({ next }) => {
    if (!role) throw new Error("no role");
    return next();
  });

export function auditedProcedure(kind: "a" | "b") {
  if (kind === "a") {
    return publicProcedure.meta({ note: "a" });
  }
  return protectedProcedure.meta({ note: "b" });
}
