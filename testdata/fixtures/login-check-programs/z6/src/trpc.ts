import { initTRPC, TRPCError } from "@trpc/server";
export interface Ctx { session: { user: string } | null }
export const createContext = (opts: { req: Request }): Ctx => ({ session: opts.req.headers.get("authorization") ? { user: "a" } : null });
const t = initTRPC.context<Ctx>().create();
const shut = t.procedure.use(({ ctx, next }) => { if (!ctx.session) throw new TRPCError({ code: "UNAUTHORIZED" }); return next(); });
const make = (p: typeof t.procedure) => t.router({ x: p.query(() => 1) });
const same = t.router({ y: shut.query(() => 1) });
export const appRouter = t.router({ open: make(t.procedure), shut: make(shut as any), a: same, b: same });
