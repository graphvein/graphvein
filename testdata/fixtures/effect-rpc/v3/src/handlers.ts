import { Effect, Stream } from "effect";
import { Domain } from "./index";

const remove = () => Effect.void;

export const UsersLive = Domain.UserRpcs.toLayer(
  Effect.gen(function* () {
    yield* Effect.void;
    function update({ name }: { name: string }) {
      return Effect.succeed(name);
    }
    return Domain.UserRpcs.of({
      UserUpdate: update,
      "users.get": () => Effect.void,
      "users.list.all": () => Stream.empty,
    });
  }),
);

export const buildFolders = Domain.FolderRpcs.toHandlersContext({ FolderDelete: remove });
