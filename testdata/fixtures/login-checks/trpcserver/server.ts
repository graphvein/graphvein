import { initTRPC, TRPCError } from "@trpc/server";
import { createHTTPServer } from "@trpc/server/adapters/standalone";
import cors from "cors";

const keys: Record<string, string> = { "key-1": "ana" };

function createContext({ req }) {
  const key = req.headers["x-api-key"];
  return { user: key ? keys[key] : undefined };
}

const t = initTRPC.context<typeof createContext>().create();

const signedIn = t.procedure.use(async (opts) => {
  const { ctx } = opts;
  if (!ctx.user) {
    throw new TRPCError({ code: "UNAUTHORIZED" });
  }
  return opts.next({ ctx: { user: ctx.user } });
});

const seen = t.router({
  me: signedIn.query(({ ctx }) => ctx.user),
  // Two builders in one.
  joined: t.procedure.concat(signedIn).query(() => "joined"),
});

const none = t.router({
  ping: t.procedure.query(() => "pong"),
});

const appRouter = t.router({ seen, none });

createHTTPServer({ router: appRouter, createContext, middleware: cors() }).listen(4001);
