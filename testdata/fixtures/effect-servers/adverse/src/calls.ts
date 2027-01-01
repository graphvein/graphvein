// EH-Q6: requests with only a path, sent by a client whose base is not known.
import { Config, Effect } from "effect";
import * as Context from "effect/Context";
import { HttpClient, HttpClientRequest } from "effect/http";

class Shop extends Context.Service<Shop, HttpClient.HttpClient>()("Shop", {
  make: Effect.gen(function* () {
    const http = yield* HttpClient.HttpClient;
    const base = yield* Config.string("SHOP_URL");
    return http.pipe(HttpClient.mapRequest(HttpClientRequest.prependUrl(base)));
  }),
}) {}
export const explore = Effect.gen(function* () {
  const http = yield* HttpClient.HttpClient;
  yield* http.get("/registry/explore");
  // Routes only end like these two: no link.
  yield* http.get("/registry/other");
  yield* http.get("/slow");
  // /old/users only ends in the path; /users stands behind another router.
  yield* (yield* Shop).get("/users");
  // A catch-all takes any path: no link, either.
  yield* http.get("/v2/orders");
});
