import { t } from "./trpc";

function more() {
  const out = { added: t.procedure.query(() => 1), before: t.procedure.query(() => "replaced") };
  return Math.random() > 2 ? { ...out } : out;
}
const key = "computed" as string;

// A spread or a computed key may add or replace keys (TR-K1): only the keys
// written after it are certain.
export const openRouter = t.router({
  // @ts-expect-error the spread replaces it
  before: t.procedure.query(() => "before"),
  ...more(),
  [key]: t.procedure.query(() => 2),
  after: t.procedure.query(() => "after"),
});

const entries = { listed: t.procedure.query(() => 1) };
entries.listed = t.procedure.query(() => 2);

// Not an object literal: a write may replace its entries (TR-K1).
export const namedRouter = t.router(entries);

// Values no row reads (TR-D, TR-K4): the rest of the router is read.
const pick = Math.random() > 2;
export const mixedRouter = t.router({
  chosen: pick ? t.procedure.query(() => 1) : t.procedure.query(() => 2),
  open: openRouter,
  named: namedRouter,
  fine: t.procedure.query(() => 3),
});

export type MixedRouter = typeof mixedRouter;
