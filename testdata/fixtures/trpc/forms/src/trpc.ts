import { initTRPC } from "@trpc/server";

const t = initTRPC.create();

export const router = t.router;

const log = t.middleware(({ next }) => next());
const readOnly = t.middleware(({ next }) => next());
const demo = Math.random() > 2;

// Both arms are builders of one instance (TR-K2).
export const base = demo ? t.procedure.use(log).use(readOnly) : t.procedure.use(log);

// Builders and functions that make one, kept in an object (TR-K2, TR-K6).
export const procedures = {
  open: base,
  withRole: (role: string) => {
    return base.use(({ next }) => next({ ctx: { role } }));
  },
  withStep: (step: number) => base.use(({ next }) => next({ ctx: { step } })),
};

// One arm comes from a value that is not followed (TR-K2).
const kept = new Map([["one", t.procedure]]);
export const unsure = demo ? kept.get("one")! : t.procedure;

// A statement replaces the function (TR-K6).
export const changed = { withRole: (_role: string) => t.procedure };
changed.withRole = () => t.procedure.use(log);

// The spread may replace the function (TR-K6).
export const replaced = { withRole: (_role: string) => t.procedure, ...(changed as object) };
