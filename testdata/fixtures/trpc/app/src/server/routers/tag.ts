import { loadPosts } from "../services";
import { createRouter, protectedProcedure, publicProcedure } from "../trpc";

const base = {
  list: publicProcedure.query(() => ["red"]),
  // The router below replaces it.
  one: publicProcedure.query(() => "red"),
};

// A function that returns entries: its procedures are written once (TR-K1).
function editing(read: typeof publicProcedure) {
  return {
    add: read.mutation(() => "added"),
    remove: protectedProcedure.mutation(() => "removed"),
  };
}

// Functions that start at the builder passed to them (TR-K6).
const checked = (procedure: typeof publicProcedure) =>
  procedure.use(({ next }) => next());

function recorded<T>(procedure: typeof publicProcedure, resolver: () => Promise<T>) {
  return procedure.meta({ note: "recorded" }).query(resolver);
}

export const tagRouter = createRouter({
  ...base,
  one: publicProcedure.mutation(() => "one"),
  ...editing(publicProcedure),
  posts: recorded(publicProcedure, () => loadPosts()),
  related: recorded(checked(publicProcedure), async () => ["blue"]),
  // A record with a name is a level too (TR-K3).
  groups: base,
});
