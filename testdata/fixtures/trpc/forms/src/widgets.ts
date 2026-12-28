import { lazy } from "@trpc/server";

import { base, router } from "./trpc";

export const widgetsRouter = router({
  clock: lazy(() => import("./clock")),
  list: base.query(() => []),
});
