import { initTRPC, TRPCError } from "@trpc/server";
import { db } from "@/server/db";
import { getSession } from "@/server/session";

export async function createTRPCContext(opts: { headers: Headers }) {
  const { session, user } = await getSession(opts.headers);
  return { db, session, user, headers: opts.headers };
}

const t = initTRPC.context<typeof createTRPCContext>().create();

export const createTRPCRouter = t.router;

// Hands the visitor's name on and lets everyone through.
const named = t.middleware(({ ctx, next }) => {
  const name = ctx.user?.id ?? "visitor";
  return next({ ctx: { name } });
});

const enforceUserIsAuthed = t.middleware(({ ctx, next }) => {
  if (!ctx.session?.user) {
    throw new TRPCError({ code: "UNAUTHORIZED" });
  }
  return next({ ctx: { session: ctx.session, user: ctx.session.user } });
});

const timing = t.middleware(async ({ path, next }) => {
  const start = Date.now();
  const result = await next();
  console.log(path, Date.now() - start);
  return result;
});

export const publicProcedure = t.procedure.use(timing);
export const greetedProcedure = publicProcedure.use(named);
export const protectedProcedure = t.procedure.use(timing).use(enforceUserIsAuthed);

export const adminProcedure = protectedProcedure.use(({ ctx, next }) => {
  if (ctx.user.role !== "admin") {
    throw new TRPCError({ code: "FORBIDDEN" });
  }
  return next();
});

// A login is asked for at night only.
export const nightProcedure = t.procedure.use(({ ctx, next }) => {
  if (isNight(new Date()) && !ctx.user) {
    throw new TRPCError({ code: "UNAUTHORIZED" });
  }
  return next();
});

function isNight(d: Date) {
  return d.getHours() > globalThis.nightfall;
}

// The same as protectedProcedure, made by a function.
export function withRole(role: string) {
  return protectedProcedure.use(({ ctx, next }) => {
    if (ctx.user.role !== role) {
      throw new TRPCError({ code: "FORBIDDEN" });
    }
    return next();
  });
}

// Another code than UNAUTHORIZED or FORBIDDEN is no login check.
export const limitedProcedure = t.procedure.use(({ ctx, next }) => {
  if (ctx.headers.get("x-count") === "101") {
    throw new TRPCError({ code: "TOO_MANY_REQUESTS" });
  }
  return next();
});
