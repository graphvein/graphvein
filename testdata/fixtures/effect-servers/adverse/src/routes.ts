import { Effect, Layer } from "effect";
import { HttpRouter, HttpServerResponse } from "effect/http";

const text = (body: string) => HttpServerResponse.text(body);
// EH-S8: the server answers /api/users, not /users.
const users = HttpRouter.add("GET", "/users", text("users"));
const Prefixed = Layer.effect(HttpRouter.HttpRouter, Effect.map(HttpRouter.HttpRouter, (router) => router.prefixed("/api")));
export const Users = users.pipe(Layer.provide(Prefixed));

// Named in a text and in a type, served by nothing.
export const debug = HttpRouter.add("GET", "/debug", text("debug"));
export const Old = HttpRouter.add("GET", "/old", text("old"));
export type OldRoute = typeof Old;
export const note = HttpRouter.add("GET", "/note", text("not the debug route"));

// EH-S4: there only with a setting.
export const Dev = HttpRouter.add("GET", "/dev", text("dev"));
export const Optional = process.env.GRAPHVEIN_FIXTURE_DEV ? Layer.mergeAll(note, Dev) : note;

// EH-SU: routers that are not followed.
const mount = (router: HttpRouter.HttpRouter) => router.add("GET", "/mounted", text("mounted"));
export const Mounted = HttpRouter.use((router) => mount(router.prefixed("/m")));
export const Chosen = HttpRouter.use((router) => {
  let at = router.prefixed("/first");
  if (!process.env.GRAPHVEIN_FIXTURE_DEV) at = router.prefixed("/second");
  return at.add("GET", "/chosen", text("chosen"));
});
// Two routes that end alike: a request for one must not reach the other.
export const Explore = Layer.mergeAll(
  HttpRouter.add("GET", "/registry/explore", text("explore")),
  HttpRouter.add("GET", "/hooks/registry/:name", text("hook")),
  HttpRouter.add("GET", "/v2/*", text("any")),
  HttpRouter.add("GET", "/archive/users", text("archive")),
);
// Served by a test alone.
export const onlyTested = HttpRouter.add("GET", "/only-tested", text("tested"));
