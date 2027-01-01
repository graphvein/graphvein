// FN-I3: the package has many parts; these are the HTTP server and a request.
import { HttpRouter, HttpClientRequest } from "effect/http";
import * as Command from "effect/cli/Command";

export const routes = HttpRouter.make();
export const load = HttpClientRequest.get("https://example.com/items");
export const cli = Command.make("shop");
