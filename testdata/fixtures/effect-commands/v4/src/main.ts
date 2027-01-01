import { Effect } from "effect";
import { Command } from "effect/cli";
import { notesCommand } from "./notes";

const login = Command.make("login", {}, () => Effect.void);
// The later of two commands with one name counts.
const older = Command.make("sync", {}, () => Effect.void);
const newer = Command.make("sync").pipe(Command.withAlias("s"));
export const cliNotes = Command.make("jot").pipe(Command.withSubcommands([notesCommand, login, older, newer]));
export const main = () => Command.run(cliNotes, { version: "1.0.0" });

// EC-D: no program runs it.
export const orphan = Command.make("orphan", {}, () => Effect.void);
