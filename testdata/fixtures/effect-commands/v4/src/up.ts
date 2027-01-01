import { Effect } from "effect";
import { Command } from "effect/cli";

export const upCommand = Command.make("up", {}, () => Effect.void).pipe(
  Command.withSubcommands([Command.make("all", {}, () => Effect.void)]),
);
export const downCommand = Command.make("down", {}, () => Effect.void);
