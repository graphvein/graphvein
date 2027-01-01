import { Effect, Layer, Schema } from "effect";
import { HttpApi, HttpApiBuilder, HttpApiEndpoint, HttpApiGroup } from "effect/http-api";

const get = (name: string, path: `/${string}`) => HttpApiEndpoint.get(name, path, { success: Schema.String });
const ok = (text: string) => () => Effect.succeed(text);

// Two APIs with one name: only the first is served.
export const MainApi = HttpApi.make("api").add(HttpApiGroup.make("main").add(HttpApiEndpoint.get("home", "/home", { success: Schema.String })));
export const MainLive = HttpApiBuilder.group(MainApi, "main", (h) => h.handle("home", ok("home")));
export const OtherApi = HttpApi.make("api").add(HttpApiGroup.make("other").add(HttpApiEndpoint.get("lost", "/lost", { success: Schema.String })));
export const OtherLive = HttpApiBuilder.group(OtherApi, "other", (h) => h.handle("lost", ok("lost")));

// EH-S1: one object with every handler.
export const BulkApi = HttpApi.make("bulk").add(
  HttpApiGroup.make("bulk")
    .add(HttpApiEndpoint.get("all", "/bulk", { success: Schema.String }))
    .add(HttpApiEndpoint.post("make", "/bulk", { success: Schema.String }))
    .add(HttpApiEndpoint.get("slow", "/bulk/slow", { success: Schema.String })),
);
const slow = () => Effect.succeed("slow");
export const BulkLive = HttpApiBuilder.group(BulkApi, "bulk", (h) =>
  h.handleAll({
    all: () => Effect.succeed("all"),
    make: ok("make"),
    slow: { handler: slow, options: { uninterruptible: true } },
  }),
);

const SpreadGroups = HttpApi.make("whole").add(HttpApiGroup.make("taken").add(HttpApiEndpoint.get("taken", "/taken", { success: Schema.String })));
export const TakenLive = HttpApiBuilder.group(SpreadGroups, "taken", (h) => h.handle("taken", ok("taken")));
// The handlers of an API that another one takes in.
export const InnerApi = HttpApi.make("inner").add(HttpApiGroup.make("inner").add(HttpApiEndpoint.get("deep", "/deep", { success: Schema.String })));
export const OuterApi = HttpApi.make("outer").addHttpApi(InnerApi);
// A group taken out of another API.
export const PickedApi = HttpApi.make("picked").add(SpreadGroups.groups.taken);
export const InnerLive = HttpApiBuilder.group(InnerApi, "inner", (h) => h.handle("deep", ok("deep")));

// EH-S9: a group that a function makes; its handlers stand here.
const crud = (name: string) => HttpApiGroup.make(name).add(get("list", `/${name}`));
const CrudApi = HttpApi.make("crud").add(crud("things"));
export const CrudLive = HttpApiBuilder.layer(CrudApi).pipe(Layer.provide(HttpApiBuilder.group(CrudApi, "things", (h) => h.handle("list", ok("list")))));

// EH-S9: a part of the handlers comes from a spread.
export const SpreadApi = HttpApi.make("spread").add(
  HttpApiGroup.make("spread").add(HttpApiEndpoint.get("first", "/spread/first", { success: Schema.String })).add(HttpApiEndpoint.get("rest", "/spread/rest", { success: Schema.String })),
);
const more = () => ({ rest: ok("rest") });
export const SpreadLive = HttpApiBuilder.group(SpreadApi, "spread", (h) => h.handleAll({ first: ok("first"), ...more() }));
