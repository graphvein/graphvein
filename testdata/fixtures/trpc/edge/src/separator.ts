import { initTRPC } from "@trpc/server";

const t = initTRPC.create({ pathSeparator: "_" });

// The key contains the separator: tRPC throws (TR-P3).
export const separatorRouter = t.router({
  by_id: t.procedure.query(() => 1),
});
