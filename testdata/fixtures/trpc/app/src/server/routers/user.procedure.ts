import { protectedProcedure, publicProcedure } from "../trpc";

// Procedures declared on their own and mounted by name (TR-K2).
export const me = protectedProcedure.query(({ ctx }) => ctx.user);

const renameProcedure = protectedProcedure
  .input((v: unknown) => v as string)
  .mutation(({ input }) => input);

export { renameProcedure };

export default publicProcedure.query(() => "guest");
