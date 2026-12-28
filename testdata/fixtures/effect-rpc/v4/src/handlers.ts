import { Effect, Stream } from "effect";
import { Admin, All, Files, Slim, Twice, Users } from "./rpcs";
import * as services from "./services";
import { loadUser } from "./services";
import { METHODS } from "./tags";

export function ping() {
  return Effect.void;
}

export const listUsers = Effect.fn("listUsers")(function* () {
  yield* services.loadUser("1");
  return ["ada"];
});

export const UsersLive = Users.toLayer(
  Effect.gen(function* () {
    const prefix = yield* Effect.succeed("user ");
    return {
      [METHODS.usersGet]: ({ id }) => loadUser(prefix + id),
      [METHODS.usersWatch]: () => Stream.make(["ada"]),
      Ping: ping,
      ListUsers: listUsers,
    };
  }),
);

const shared = Files.of({
  "files.read": () => Stream.make("line"),
  "files.write"({ path }) {
    return services.writeFile(path);
  },
});

export const FilesLive = Files.toLayer(Effect.succeed(shared));

export const SlimLive = Slim.toLayer(
  Effect.sync(() =>
    Slim.of({
      ...shared,
      Extra: () => Effect.void,
      [METHODS.usersGet]: ({ id }) => loadUser(id),
      [METHODS.usersWatch]: () => Stream.empty,
    }),
  ),
);

export const PingLive = All.toLayerHandler("Ping", ping);

export const AdminLive = Admin.toLayer({
  "admin.files.read": () => Stream.empty,
  "admin.files.write": () => Effect.succeed(0),
});

export const TwiceLive = Twice.toLayer({ Same: () => Effect.succeed(1) });

export const buildFiles = Files.toHandlers(shared);
