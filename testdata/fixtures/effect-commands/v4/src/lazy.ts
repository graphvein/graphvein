// EC-4: the list of subcommands is built when the code runs.
import { Effect } from "effect";
import { Command } from "effect/cli";

const entries = [
  { name: "up", load: () => import("./up").then((m) => m.upCommand) },
  { name: "down", load: () => import("./up").then((m) => m.downCommand) },
];
async function build() {
  const subcommands = await Promise.all(entries.map((entry) => entry.load()));
  return Command.make("lazy").pipe(Command.withSubcommands(subcommands));
}
export const cliLazy = Effect.promise(() => build());
export const main = () => cliLazy.pipe(Effect.flatMap((command) => Command.runWith(command, { version: "1.0.0" })([])));
