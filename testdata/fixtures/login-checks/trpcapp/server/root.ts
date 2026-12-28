import { createTRPCRouter } from "@/server/trpc";
import { noneRouter } from "@/server/routers/none";
import { seenRouter } from "@/server/routers/seen";
import { unknownRouter } from "@/server/routers/unknown";

export const appRouter = createTRPCRouter({ seen: seenRouter, none: noneRouter, unknown: unknownRouter });
