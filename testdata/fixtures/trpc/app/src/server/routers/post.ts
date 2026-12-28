import { auditedProcedure, createRouter, protectedProcedure, publicProcedure, withRole } from "../trpc";
import { healthCheck, loadPosts } from "../services";

function countPosts() {
  return 3;
}

export const postRouter = createRouter({
  all: publicProcedure.query(() => loadPosts()),
  byId: publicProcedure
    .input((v: unknown) => v as { id: string })
    .query(({ input }) => input.id),
  create: withRole("editor")
    .input((v: unknown) => v as { title: string })
    .mutation(({ input }) => input.title),
  audited: auditedProcedure("a").query(() => "audited"),
  count: publicProcedure.query(countPosts),
  health: publicProcedure.query(healthCheck),
  onAdd: protectedProcedure.subscription(async function* () {
    yield "added";
  }),
  "with-dash": publicProcedure.query(() => 1),
  // A plain object is a level of the path (TR-K3).
  comments: {
    list: publicProcedure.query(() => ["one"]),
    votes: {
      up: publicProcedure.mutation(() => 1),
    },
  },
  // A router written in place continues the path (TR-K4).
  drafts: createRouter({
    list: publicProcedure.query(() => ["draft"]),
  }),
});
