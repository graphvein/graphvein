import { initTRPC, TRPCError } from "@trpc/server";
export interface Ctx { session: { user: string } | null }
export const createContext = (opts: { req: Request }): Ctx => ({ session: opts.req.headers.get("authorization") ? { user: "a" } : null });
const t = initTRPC.context<Ctx>().create();
const need = () => new TRPCError({ code: "UNAUTHORIZED" });
async function check(ctx: Ctx) { if (!ctx.session) throw need(); }
function same(ctx: Ctx) { if (!ctx.session) throw need(); }
async function user(ctx: Ctx) { return ctx.session; }
const mw1 = t.middleware(({ ctx, next }) => { check(ctx).catch(() => {}); return next(); });
const mw2 = t.middleware(async ({ ctx, next }) => { await check(ctx); return next(); });
const mw3 = t.middleware(async ({ ctx, next }) => { const u = user(ctx); if (!u) throw need(); return next(); });
const mw4 = t.middleware(async ({ ctx, next }) => { const u = await user(ctx); if (!u) throw need(); return next(); });
const mw5 = t.middleware(({ ctx, next }) => { try { if (!ctx.session) throw need(); } finally { return next(); } });
const mw6 = t.middleware(({ ctx, next }) => { try { same(ctx); } finally { console.debug("x"); } return next(); });
const mw7 = t.middleware(({ ctx, next }) => { check(ctx); return next(); });
const mw8 = t.middleware(({ ctx, next }) => check(ctx).then(() => next()));
const mw9 = t.middleware(async ({ ctx, next }) => { try { return await next(); } finally { same(ctx); } });
export const router = t.router;
export const appRouter = t.router({
  m1: t.procedure.use(mw1).query(() => "data"), m2: t.procedure.use(mw2).query(() => "data"), m3: t.procedure.use(mw3).query(() => "data"),
  m4: t.procedure.use(mw4).query(() => "data"), m5: t.procedure.use(mw5).query(() => "data"), m6: t.procedure.use(mw6).query(() => "data"),
  m7: t.procedure.use(mw7).query(() => "data"), m8: t.procedure.use(mw8).query(() => "data"), m9: t.procedure.use(mw9).query(() => "data"),
  p1: t.procedure.query(({ ctx }) => { check(ctx); return "data"; }), p2: t.procedure.query(async ({ ctx }) => { await check(ctx); return "data"; }),
});
