// EC-6: two commands of one name that share nothing. The program runs the one
// with fewer subcommands, and nothing Graphvein reads says so.
import { Command } from "effect/cli";
import { Effect } from "effect";

const add = Command.make("add", {}, () => Effect.void);
const x = Command.make("x", {}, () => Effect.void);
const y = Command.make("y", {}, () => Effect.void);
const small = Command.make("app").pipe(Command.withSubcommands([add]));
export const big = Command.make("app").pipe(Command.withSubcommands([x, y]));
const run = (root: Command.Command.Any) => Command.runWith(root as never, { version: "1.0.0" })([]);
const pick = async () => (await Promise.resolve({ small })).small;
export const main = async () => run(await pick());
export const cliTwins = small;
