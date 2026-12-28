import { lazy } from "@trpc/server";

import { base, changed, procedures, replaced, router, unsure } from "./trpc";

// The router that a function makes, named by its return type (TR-K8).
export const createAppRouter = (name: () => string) => {
  return router({
    settings: createSettingsRouter(),
    whoami: base.query(() => name()),
    admin: procedures.withRole("admin").mutation(() => "admin"),
    step: procedures.withStep(1).query(() => 1),
    open: procedures.open.query(() => "open"),
    widgets: lazy(() => import("./widgets")),
  });
};
function createSettingsRouter() {
  return router({ get: base.query(() => "get") });
}
export type AppRouter = ReturnType<typeof createAppRouter>;

export const appRouter = createAppRouter(() => "me");

export const laterRouter = router({ later: base.query(() => "later") });
export async function loadRouter() {
  return laterRouter;
}
export type LoadedRouter = Awaited<ReturnType<typeof loadRouter>>;

// Forms that are not read: the rest of the router is.
export const looseRouter = router({
  unsure: unsure.query(() => 1),
  changed: changed.withRole("x").query(() => 1),
  replaced: replaced.withRole("x").query(() => 1),
  fine: base.query(() => 1),
});
export type LooseRouter = typeof looseRouter;

// Two returns: the function's result is not read (TR-K6).
const one = router({ item: base.query(() => 1) });
const two = router({ item: base.query(() => 2) });
export function pickRouter(first: boolean) {
  if (first) return one;
  return two;
}
export type PickedRouter = ReturnType<typeof pickRouter>;
