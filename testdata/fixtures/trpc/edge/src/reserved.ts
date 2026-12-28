import { t } from "./trpc";

// A reserved key: tRPC throws (TR-P2).
export const reservedRouter = t.router({
  apply: t.procedure.query(() => 1),
  item: t.procedure.query(() => 2),
});
