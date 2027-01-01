import { Effect } from "effect";
import { Command } from "./cli";

const list = Command.make("list", {}, () => Effect.void);
export const cliHanded = Command.make("handed").pipe(Command.withSubcommands([list]));
export const main = Command.run(cliHanded, { version: "1.0.0" });
