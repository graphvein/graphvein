import { lazy } from "@trpc/server";

import { inner } from "./root";
import { t } from "./trpc";

// A router that lazy() loads brings its own lazy routers, also before 11.22;
// one mounted in it loses its own as anywhere else (TR-K5).
export const outerRouter = t.router({
  deep: lazy(() => import("./slow")),
  mid: inner,
});
