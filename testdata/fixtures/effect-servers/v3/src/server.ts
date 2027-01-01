import { HttpApi, HttpApiBuilder, HttpApiEndpoint, HttpApiGroup, HttpApiSchema } from "@effect/platform";
import { Effect, Layer, Schema } from "effect";
import * as Serve from "./serve";

// EH-S2: the path is a tagged template.
const id = HttpApiSchema.param("id", Schema.String);
// A function of the repository that adds the errors every endpoint has.
class Broken extends Schema.TaggedError<Broken>()("Broken", {}) {}
const withErrors = <E extends HttpApiEndpoint.HttpApiEndpoint.AnyWithProps>(endpoint: E) => endpoint.addError(Broken);
class Notes extends HttpApiGroup.make("notes")
  .add(withErrors(HttpApiEndpoint.get("all", "/notes")).addSuccess(Schema.String))
  .add(HttpApiEndpoint.get("one")`/notes/${id}`.addSuccess(Schema.String))
  .add(HttpApiEndpoint.del("drop")`/notes/${HttpApiSchema.param("key", Schema.String)}/all`.addSuccess(Schema.String)) {}
class Api extends HttpApi.make("notes-api").add(Notes).prefix("/api") {}

const NotesLive = HttpApiBuilder.group(Api, "notes", (handlers) =>
  Effect.gen(function* () {
    yield* Effect.void;
    return handlers
      .handle("all", () => Effect.succeed("all"))
      .handle("one", () => Effect.succeed("one"))
      .handle("drop", () => Effect.succeed("drop"));
  }),
);
const ApiLive = HttpApiBuilder.api(Api).pipe(Layer.provide(NotesLive));
export const webServer = () => Serve.serveApi(ApiLive);
