import { Effect } from "effect";
import { HttpClient, HttpClientRequest } from "effect/unstable/http";

export const sendBeta = Effect.gen(function* () {
  const http = (yield* HttpClient.HttpClient).pipe(
    HttpClient.mapRequest(HttpClientRequest.prependUrl("https://beta.example")),
  );
  yield* http.execute(HttpClientRequest.put("items"));
});
