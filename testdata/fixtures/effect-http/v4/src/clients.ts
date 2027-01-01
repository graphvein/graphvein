// Rows EH-Q9 to EH-Q11: the method of a step, several clients, and clients made
// from an API.
import { Effect, Schema } from "effect";
import * as Context from "effect/Context";
import { HttpClient, HttpClientRequest } from "effect/http";
import { HttpApi, HttpApiClient, HttpApiEndpoint, HttpApiGroup } from "effect/http-api";

// EH-Q9: what is sent is POST and DELETE.
export const sendMethod = HttpClient.execute(HttpClientRequest.get("https://api.example/orders").pipe(HttpClientRequest.setMethod("POST")));
export const sendModified = HttpClient.execute(HttpClientRequest.modify(HttpClientRequest.get("https://api.example/order"), { method: "DELETE" }));

// EH-Q2: a client of its own for a setting: the address is not known, the call is.
export const sendChosen = Effect.gen(function* () {
  const base = yield* HttpClient.HttpClient;
  const client = process.env.SHOP ? base.pipe(HttpClient.mapRequest(HttpClientRequest.prependUrl("https://a.example"))) : base;
  yield* client.get("https://chosen.example/x");
});
export const sendLet = Effect.gen(function* () {
  let client = yield* HttpClient.HttpClient;
  if (process.env.SHOP) client = client.pipe(HttpClient.mapRequest(HttpClientRequest.prependUrl("https://b.example")));
  yield* client.get("https://let.example/x");
});

const Orders = HttpApiGroup.make("orders")
  .add(HttpApiEndpoint.get("list", "/orders", { success: Schema.String }))
  .add(HttpApiEndpoint.delete("drop", "/orders/:id/lines/:line", { params: { id: Schema.String, line: Schema.String }, success: Schema.String }));
const Top = HttpApiGroup.make("top", { topLevel: true }).add(HttpApiEndpoint.get("health", "/health", { success: Schema.String }));
export const ShopApi = HttpApi.make("shop").add(Orders).add(Top).prefix("/v2");

// EH-Q10 and EH-Q11.
export const sendMade = Effect.gen(function* () {
  const client = yield* HttpApiClient.make(ShopApi, { baseUrl: "https://shop.example" });
  yield* Effect.ignore(client.orders.list());
  yield* Effect.ignore(client.orders.drop({ params: { id: "7", line: "2" } }));
  yield* Effect.ignore(client.health());
});
export class ShopClient extends Context.Service<ShopClient>()("ShopClient", {
  make: Effect.gen(function* () {
    const httpClient = (yield* HttpClient.HttpClient).pipe(HttpClient.mapRequest(HttpClientRequest.prependUrl("https://group.example/base")));
    const orders = yield* HttpApiClient.group(ShopApi, { group: "orders", httpClient });
    return { list: () => orders.list() };
  }),
}) {}
export const sendGroup = Effect.flatMap(ShopClient.make, (shop) => Effect.ignore(shop.list()));
export const sendEndpoint = Effect.gen(function* () {
  const httpClient = yield* HttpClient.HttpClient;
  const drop = yield* HttpApiClient.endpoint(ShopApi, { group: "orders", endpoint: "drop", httpClient, baseUrl: "https://one.example" });
  yield* Effect.ignore(drop({ params: { id: "8", line: "3" } }));
});
export const sendTransformed = Effect.gen(function* () {
  const client = yield* HttpApiClient.make(ShopApi, { transformClient: HttpClient.mapRequest(HttpClientRequest.prependUrl("https://moved.example")) });
  yield* Effect.ignore(client.orders.list());
});
