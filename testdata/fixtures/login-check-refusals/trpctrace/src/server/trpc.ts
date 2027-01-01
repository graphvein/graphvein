import { initTRPC } from "@trpc/server";
import * as otel from "@opentelemetry/api";
import { getServerSession } from "next-auth";
import { signIn } from "./errors";
import { getAuthOptions } from "./options";

export const createContext = async (opts: any) => {
  const session = await getServerSession(opts.req, opts.res, getAuthOptions());
  return { session };
};
const t = initTRPC.context<typeof createContext>().create();
const tracer = otel.trace.getTracer("api");

// Both read the login for a label only.
const withLabel = t.middleware(async (opts) => {
  const labelled = otel.context.active().setValue(Symbol.for("user"), opts.ctx.session?.user?.email);
  return otel.context.with(labelled, () => opts.next());
});
const withSpan = t.middleware(({ path, next, ctx }) =>
  tracer.startActiveSpan(path, async (span) => {
    try {
      span.setAttribute("user", ctx.session?.user?.id);
      return await next();
    } finally {
      span.end();
    }
  }),
);
const requireUser = t.middleware(({ ctx, next }) => {
  if (!ctx.session) {
    throw signIn();
  }
  return next({ ctx: { session: ctx.session } });
});

export const router = t.router;
export const tracedProcedure = t.procedure.use(withLabel).use(withSpan);
export const userProcedure = tracedProcedure.use(requireUser);
