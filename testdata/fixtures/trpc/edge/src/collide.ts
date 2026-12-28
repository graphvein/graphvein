import { t } from "./trpc";

// Two procedures at one path: tRPC throws when the module loads (TR-P1).
export const collideRouter = t.router({
  "a.b": t.procedure.query(() => 1),
  a: { b: t.procedure.query(() => 2), c: t.procedure.query(() => 3) },
});
