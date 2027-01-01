import { Effect, Layer } from "effect";
import { HttpApiBuilder } from "effect/http-api";
import { ShopApi, Signed } from "./api";

const listUsers = () => Effect.succeed("list");
export const UsersLive = HttpApiBuilder.group(ShopApi, "users", (handlers) =>
  handlers
    .handle("list", listUsers)
    .handle("one", () => Effect.succeed("one"))
    .handle("search", () => Effect.succeed("search")),
);
export const FilesLive = HttpApiBuilder.group(
  ShopApi,
  "files",
  Effect.fnUntraced(function* (handlers) {
    yield* Effect.void;
    return handlers
      .handle("root", () => Effect.succeed("root"))
      .handle("drop", () => Effect.succeed("drop"))
      .handle("late", () => Effect.succeed("late"));
  }),
);
export const SignedLive = Layer.succeed(Signed, (effect) => effect);
