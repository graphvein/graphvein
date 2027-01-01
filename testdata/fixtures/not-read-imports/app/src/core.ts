// The core of Effect alone shows nothing. HttpRouter in a comment is no use.
import * as Effect from "effect/Effect";
import { Layer } from "effect";

export const none = Effect.succeed(Layer);
