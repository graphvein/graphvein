import { Schema } from "effect";
import { HttpApi, HttpApiEndpoint, HttpApiGroup, HttpApiMiddleware } from "effect/http-api";

export class Signed extends HttpApiMiddleware.Service<Signed>()("Signed") {}
const BASE = "/api";
const search = HttpApiEndpoint.make("POST")("search", `${BASE}/users/search`, { success: Schema.String });

// A function of the repository that adds a middleware.
const signed = <E extends HttpApiEndpoint.Top>(endpoint: E) => endpoint.middleware(Signed);

export const UsersGroup = HttpApiGroup.make("users")
  .add(signed(HttpApiEndpoint.get("list", "/api/users", { success: Schema.String })))
  .add(
    HttpApiEndpoint.get("one", "/api/users/:id", { params: { id: Schema.String }, success: Schema.String }).middleware(Signed),
    search,
  );
// EH-S3: a prefix holds for the endpoints that are in the group by then.
export const FilesGroup = HttpApiGroup.make("files")
  .add(HttpApiEndpoint.get("root", "/", { success: Schema.String }))
  .add(HttpApiEndpoint.delete("drop", "/:name", { params: { name: Schema.String }, success: Schema.String }))
  .prefix("/files")
  .add(HttpApiEndpoint.get("late", "/late", { success: Schema.String }));
export class ShopApi extends HttpApi.make("shop").add(UsersGroup).add(FilesGroup).prefix("/v1") {}

// EH-S6: declared, with no handler in the repository.
export const RemoteApi = HttpApi.make("remote").add(
  HttpApiGroup.make("jobs").add(HttpApiEndpoint.get("jobs", "/jobs", { success: Schema.String })),
);
