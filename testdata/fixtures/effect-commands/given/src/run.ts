import { Command } from "effect/cli";

// EC-6: the program runs the command it is given.
export const runProgram = (root: Command.Command.Any) => Command.runWith(root as never, { version: "1.0.0" })([]);
