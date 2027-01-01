// EH-S5: routes given to the router itself.
import { Effect, Layer } from "effect";
import { HttpRouter, HttpServerResponse } from "effect/http";

const HOOKS = "/hooks";
const health = Effect.succeed(HttpServerResponse.text("ok"));
export const healthRoute = HttpRouter.add("GET", "/health", health);
export const hookRoute = HttpRouter.add("POST", `${HOOKS}/:source`, Effect.succeed(HttpServerResponse.text("hook")));
export const assetRoute = HttpRouter.add("*", "/assets/*", HttpServerResponse.text("asset"));
export const adminRoutes = HttpRouter.use((router) => {
  const admin = router.prefixed("/admin");
  return Effect.all([
    admin.add("GET", "/", HttpServerResponse.text("admin")),
    admin.add("GET", "/logs", HttpServerResponse.text("logs")),
  ]);
});
export const listed = HttpRouter.addAll([HttpRouter.route("GET", "/a", HttpServerResponse.text("a"))], { prefix: "/listed" });
export const effectRoute = HttpRouter.use(
  Effect.fnUntraced(function* (router) {
    yield* router.add("PUT", "/state", HttpServerResponse.text("state"));
  }),
);
// EH-SU: a parameter with a pattern of its own.
export const patternRoute = HttpRouter.add("GET", "/orders/:id(\\d+)", HttpServerResponse.text("order"));
// EH-S4: no server names this one.
export const unusedRoute = HttpRouter.add("GET", "/unused", HttpServerResponse.text("unused"));
export const AllRoutes = Layer.mergeAll(healthRoute, hookRoute, assetRoute, adminRoutes, listed, effectRoute, patternRoute);
