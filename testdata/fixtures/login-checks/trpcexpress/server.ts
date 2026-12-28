import { initTRPC, TRPCError } from "@trpc/server";
import { createExpressMiddleware } from "@trpc/server/adapters/express";
import express from "express";
import { guests } from "company-guests";

const t = initTRPC.create();

const signedIn = t.procedure.use(({ ctx, next }) => {
  if (!ctx.user) {
    throw new TRPCError({ code: "UNAUTHORIZED" });
  }
  return next();
});

const unknown = t.router({
  // What Express runs in front of the adapter is not read.
  open: t.procedure.query(() => "ok"),
  // It asks for what a step in front may have stored for a guest.
  stored: signedIn.query(({ ctx }) => ctx.user),
});

// No adapter that serves this router was found.
const parts = t.router({ unknown: t.router({ alone: t.procedure.query(() => "ok") }) });

const app = express();
app.use(guests());
app.use("/trpc", createExpressMiddleware({ router: t.router({ unknown }), createContext: ({ req }) => ({ user: req.user }) }));
app.listen(4002);
