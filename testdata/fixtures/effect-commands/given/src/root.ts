import { Effect } from "effect";
import { Command } from "effect/cli";

const push = Command.make("push", {}, () => Effect.void);
const pull = Command.make("pull", {}, () => Effect.void);
const beta = Command.make("beta", {}, () => Effect.void);

// EC-5: the list goes through a function that is not followed.
function sorted<T extends Command.Command.Any>(list: ReadonlyArray<T>, on: boolean): ReadonlyArray<T> {
  if (on) return [...list].reverse();
  return list;
}
export const rootFor = (on: boolean) =>
  Command.make("shelf").pipe(Command.withSubcommands(sorted([push, pull, ...(on ? [beta] : [])], on)));
export const cliShelf = rootFor(true);
