// EH-Q8: the base is a setting of the environment with a default.
import { Config, Context, Effect, Layer } from "effect";
import { HttpClient, HttpClientRequest } from "effect/http";

export const sendBilling = Effect.gen(function* () {
  const base = yield* Config.String("BILLING_URL").pipe(Config.withDefault("https://api.stripe.com"));
  const http = yield* HttpClient.HttpClient;
  yield* http.execute(HttpClientRequest.get("/invoices").pipe(HttpClientRequest.prependUrl(base)));
});

// One of two services, as a setting decides: only one of them sends requests.
type PaymentsApi = {
  readonly execute: (request: HttpClientRequest.HttpClientRequest) => Effect.Effect<unknown, unknown>;
};
const makePayments = Effect.gen(function* () {
  const http = yield* HttpClient.HttpClient;
  return {
    execute: (request) => {
      const signed = request.pipe(HttpClientRequest.prependUrl("https://pay.example"), HttpClientRequest.acceptJson);
      return http.execute(signed);
    },
  } satisfies PaymentsApi;
});
const noPayments: PaymentsApi = { execute: () => Effect.die(new Error("not set up")) };
export class Payments extends Context.Service<Payments, PaymentsApi>()("Payments", {
  make: Effect.gen(function* () {
    const on = yield* Config.String("PAYMENTS").pipe(Config.withDefault("on"));
    return on === "on" ? yield* makePayments : noPayments;
  }),
}) {
  static readonly layer = Layer.effect(this, this.make);
}
export const sendCharge = Effect.gen(function* () {
  const payments = yield* Payments;
  yield* payments.execute(HttpClientRequest.post("/v1/charges"));
}).pipe(Effect.provide(Payments.layer));
