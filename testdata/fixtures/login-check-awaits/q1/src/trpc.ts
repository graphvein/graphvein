import { initTRPC, TRPCError } from "@trpc/server";
type User = { user: string } | null;
export interface Ctx { session: User; later: any; load: () => Promise<User> }
async function getUser(req: Request): Promise<User> { return req.headers.get("authorization") ? { user: "a" } : null; }
export const createContext = async (opts: { req: Request }): Promise<Ctx> => ({ session: await getUser(opts.req), later: getUser(opts.req), load: () => getUser(opts.req) });
const t = initTRPC.context<Ctx>().create();
const need = () => new TRPCError({ code: "UNAUTHORIZED" });
const tick = () => new Promise((r) => setTimeout(r, 1));
async function check(ctx: Ctx) { if (!ctx.session) throw need(); }
const authed = t.procedure.use(async ({ ctx, next }) => { if (!ctx.session) throw need(); return next(); });
const mw1 = t.middleware(async ({ ctx, next }) => { if (!ctx.later) throw need(); return next(); });
const mw2 = t.middleware(async ({ ctx, next }) => { if (!(await ctx.later)) throw need(); return next(); });
const mw3 = t.middleware(async ({ ctx, next }) => { const u = ctx.load(); if (!u) throw need(); return next(); });
const mw4 = t.middleware(async ({ ctx, next }) => { const u = await ctx.load(); if (!u) throw need(); return next(); });
const mw5 = t.middleware(async ({ ctx, next }) => { const p = check(ctx); try { await p; } catch {} return next(); });
const mw6 = t.middleware(async ({ ctx, next }) => { const [r] = await Promise.all([next(), check(ctx)]); return r; });
const mw7 = t.middleware(async ({ ctx, next }) => { const [r] = await Promise.all([next(), check(ctx).catch(() => {})]); return r; });
const mw8 = t.middleware(async ({ ctx, next }) => { const p = check(ctx); const r = await next(); await p; return r; });
const mw9 = t.middleware(async ({ ctx, next }) => { const r = await next(); check(ctx).catch(() => {}); return r; });
const mwa = t.middleware(async ({ ctx, next }) => { await Promise.any([check(ctx), tick()]); return next(); });
const mwb = t.middleware(async ({ ctx, next }) => { const s = getUser(new Request("http://x")); if (!s) throw need(); return next({ ctx: { s } }); });
const mwc = t.middleware(async (opts) => { check(opts.ctx).catch(() => {}); return opts.next(); });
const mwd = t.middleware(async (opts) => { await check(opts.ctx); return opts.next(); });
const mwe = t.middleware(({ ctx, next }) => check(ctx).catch(() => {}).then(() => next()));
const mwf = t.middleware(({ ctx, next }) => check(ctx).finally(() => {}).then(() => next()));
export const appRouter = t.router({
  m1: t.procedure.use(mw1).query(() => "data"), m2: t.procedure.use(mw2).query(() => "data"), m3: t.procedure.use(mw3).query(() => "data"), m4: t.procedure.use(mw4).query(() => "data"),
  m5: t.procedure.use(mw5).query(() => "data"), m6: t.procedure.use(mw6).query(() => "data"), m7: t.procedure.use(mw7).query(() => "data"), m8: t.procedure.use(mw8).query(() => "data"),
  m9: t.procedure.use(mw9).query(() => "data"), ma: t.procedure.use(mwa).query(() => "data"), mb: t.procedure.use(mwb).query(() => "data"), mc: t.procedure.use(mwc).query(() => "data"),
  md: t.procedure.use(mwd).query(() => "data"), me: t.procedure.use(mwe).query(() => "data"), mf: t.procedure.use(mwf).query(() => "data"),
  n1: authed.query(() => "data"), n2: t.procedure.query(({ ctx }) => { if (!ctx.later) throw need(); return "data"; }),
});
