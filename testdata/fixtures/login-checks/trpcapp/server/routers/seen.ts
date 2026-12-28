import { TRPCError } from "@trpc/server";
import { adminProcedure, createTRPCRouter, protectedProcedure, publicProcedure, withRole } from "@/server/trpc";

export const seenRouter = createTRPCRouter({
  builder: protectedProcedure.query(({ ctx }) => ctx.db.list()),
  admin: adminProcedure.mutation(() => "removed"),
  factory: withRole("editor").query(() => "drafts"),
  // The check stands in the procedure's own function.
  resolver: publicProcedure.query(({ ctx }) => {
    if (!ctx.user) {
      throw new TRPCError({ code: "UNAUTHORIZED", message: "Sign in first" });
    }
    return ctx.db.list();
  }),
});
