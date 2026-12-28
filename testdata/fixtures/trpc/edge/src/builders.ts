import { t } from "./trpc";

const builders = new Map([["one", t.procedure]]);

function other() {
  return builders.get("one")!;
}

// The builder is not followed (TR-K2): no procedure is claimed.
export const looseRouter = t.router({
  item: other().query(() => 1),
});

// Another library with the same method names.
const db = { query: (f: () => number) => f() };
export const rows = { all: db.query(() => 1) };
