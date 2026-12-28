import { initTRPC } from "@trpc/server";

export const t = initTRPC.create();
export const pub = t.procedure;
