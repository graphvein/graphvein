import { initTRPC, TRPCError } from "@trpc/server";
import { createExpressMiddleware } from "@trpc/server/adapters/express";
import express from "express";
import { guests } from "company-guests";

const t = initTRPC.create();

const signedIn = t.procedure.use(({ ctx, next }) => {
  if (!ctx.token) {
    throw new TRPCError({ code: "UNAUTHORIZED" });
  }
  return next();
});

const known = t.procedure.use(({ ctx, next }) => {
  if (!ctx.req.user) {
    throw new TRPCError({ code: "UNAUTHORIZED" });
  }
  return next();
});

const seen = t.router({
  // The context comes from the header alone: no step in front can store a
  // guest in it.
  header: signedIn.query(({ ctx }) => ctx.token),
});

const unknown = t.router({
  // It asks for what a step in front may have stored for a guest.
  behind: known.query(({ ctx }) => ctx.req.user),
  inside: t.procedure.query(({ ctx }) => {
    if (!ctx.req.user) {
      throw new TRPCError({ code: "UNAUTHORIZED" });
    }
    return "ok";
  }),
});

const app = express();
app.use(guests());
app.use(
  "/trpc",
  createExpressMiddleware({
    router: t.router({ seen, unknown }),
    createContext: ({ req }) => ({ req, token: req.headers.authorization ?? null }),
  }),
);
app.listen(4003);
