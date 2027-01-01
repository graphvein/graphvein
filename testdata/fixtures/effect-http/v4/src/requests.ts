// Requests of Effect's HTTP client. The oracle runs every export that starts
// with "send" and compares what it asks for with the record at its line.
import { Effect, Layer, flow } from "effect";
import * as Context from "effect/Context";
import * as HttpClient from "effect/http/HttpClient";
import * as HttpClientRequest from "effect/http/HttpClientRequest";
import { MAIL_API, UPLOADS } from "./addresses";

// EH-Q1: a whole address, a constant, a template, a method of its own.
export const sendModels = HttpClientRequest.get("https://api.openai.com/v1/models").pipe(
  HttpClientRequest.bearerToken("t"),
  HttpClientRequest.acceptJson,
  HttpClient.execute,
);
export const sendUpload = HttpClient.execute(HttpClientRequest.post(UPLOADS));
const removeFile = (id: string) => HttpClient.execute(HttpClientRequest.delete(`https://files.example/files/${id}`));
export const sendRemove = removeFile("7");
export const sendTrace = HttpClient.execute(HttpClientRequest.make("PATCH")("https://files.example/files", { urlParams: { all: "1" } }));

// EH-Q2: a verb of the library, and of a client.
export const sendStatus = HttpClient.get("https://status.example/health?deep=1");
export const sendPing = Effect.gen(function* () {
  const http = yield* HttpClient.HttpClient;
  const client = http.pipe(HttpClient.filterStatusOk, HttpClient.retryTransient({ times: 2 }));
  yield* client.put("https://status.example/ping");
});

// EH-Q5: the base stands in the client, far from the call.
export class Mail extends Context.Service<Mail, HttpClient.HttpClient>()("Mail") {}
const makeMail = Effect.fnUntraced(function* (token: string) {
  const http = yield* HttpClient.HttpClient;
  return Mail.of(
    http.pipe(
      HttpClient.mapRequest((request) =>
        request.pipe(HttpClientRequest.prependUrl(MAIL_API), HttpClientRequest.bearerToken(token)),
      ),
      HttpClient.filterStatusOk,
    ),
  );
});
export const MailLive = Layer.effect(Mail, makeMail("t"));
export const sendMail = Effect.gen(function* () {
  const mail = yield* Mail;
  const request = yield* HttpClientRequest.post("/emails").pipe(HttpClientRequest.bodyJson({ to: "a" }));
  yield* mail.execute(request);
}).pipe(Effect.provide(MailLive));
export const sendMailList = Effect.gen(function* () {
  const mail = yield* Mail;
  yield* mail.get("emails");
}).pipe(Effect.provide(MailLive));

// The base through flow(...), and through a function that is given the client.
export const sendFlow = Effect.gen(function* () {
  const client = HttpClient.mapRequest(
    yield* HttpClient.HttpClient,
    flow(HttpClientRequest.acceptJson, HttpClientRequest.prependUrl("https://flow.example/api/")),
  );
  yield* client.del("/items/1");
});
const withBase = (client: HttpClient.HttpClient) =>
  client.pipe(HttpClient.mapRequest(HttpClientRequest.prependUrl("https://base.example/v2")));
export const sendWithBase = Effect.gen(function* () {
  const client = withBase(yield* HttpClient.HttpClient);
  yield* client.get("/users");
});
export const sendMapped = Effect.gen(function* () {
  const client = yield* HttpClient.HttpClient.pipe(
    Effect.map(HttpClient.mapRequest(HttpClientRequest.prependUrl("https://mapped.example"))),
  );
  yield* Effect.flatMap(Effect.succeed(HttpClientRequest.get("/one")), client.execute);
});

// EH-Q7: a function that sends what it is given, with a base of its own.
export class Chat extends Context.Service<
  Chat,
  { readonly execute: (request: HttpClientRequest.HttpClientRequest) => Effect.Effect<unknown, unknown> }
>()("Chat") {}
export const ChatLive = Layer.effect(
  Chat,
  Effect.gen(function* () {
    const http = yield* HttpClient.HttpClient;
    return Chat.of({
      execute: (request) => http.execute(request.pipe(HttpClientRequest.prependUrl("https://chat.example"))),
    });
  }),
);
export const sendChat = Effect.gen(function* () {
  const chat = yield* Chat;
  yield* chat.execute(HttpClientRequest.post("/api/chat.post"));
}).pipe(Effect.provide(ChatLive));
const authorized = (request: HttpClientRequest.HttpClientRequest) =>
  request.pipe(HttpClientRequest.setHeader("x-key", "k"));
export const sendAuthorized = HttpClient.execute(authorized(HttpClientRequest.head("https://auth.example/me")));
