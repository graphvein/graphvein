// What is not read: no address is claimed for any of these.
import { Effect } from "effect";
import { HttpClient, HttpClientRequest } from "effect/http";

// EH-U: a step that writes the address in its own way.
export const sendUpdated = HttpClient.execute(
  HttpClientRequest.get("https://old.example/a").pipe(HttpClientRequest.updateUrl((u) => u.replace("old", "new"))),
);
export const sendSet = Effect.gen(function* () {
  const client = (yield* HttpClient.HttpClient).pipe(
    HttpClient.mapRequest(HttpClientRequest.setUrl("https://proxy.example/in")),
  );
  yield* client.get("https://direct.example/a");
});
// EH-U: two clients that do different things to one request.
export const sendTwice = Effect.gen(function* () {
  const http = yield* HttpClient.HttpClient;
  const request = HttpClientRequest.get("/same");
  yield* http.pipe(HttpClient.mapRequest(HttpClientRequest.prependUrl("https://one.example"))).execute(request);
  yield* http.pipe(HttpClient.mapRequest(HttpClientRequest.prependUrl("https://two.example"))).execute(request);
});
// EH-Q6: only a path; the client that sends it is given by the caller.
export const readUsage = Effect.gen(function* () {
  const http = yield* HttpClient.HttpClient;
  return yield* http.get("/usage");
});
export const sendUsage = readUsage.pipe(
  Effect.provideServiceEffect(
    HttpClient.HttpClient,
    Effect.map(HttpClient.HttpClient, HttpClient.mapRequest(HttpClientRequest.prependUrl("https://usage.example"))),
  ),
);
// Not the library: a name that looks like it.
const cache = { get: (key: string) => key, execute: (key: string) => key };
export const cached = cache.get("https://not-a-request.example/a") + cache.execute("https://not.example/b");
