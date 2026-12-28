import { audit } from "company-audit";
import { createTRPCRouter, nightProcedure, publicProcedure } from "@/server/trpc";

export const unknownRouter = createTRPCRouter({
  night: nightProcedure.query(() => "stars"),
  // A middleware of a package that is not read.
  library: publicProcedure.use(audit).query(() => "written"),
});
