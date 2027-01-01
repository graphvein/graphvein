import { Effect } from "effect";
import * as Command from "effect/cli/Command";
import { labelled } from "./labels";

function runAdd(_: {}) {
  return Effect.void;
}
export const addCommand = Command.make("add", {}, runAdd);
const listCommand = Command.make("list").pipe(Command.withAlias("ls"), Command.withHandler(() => Effect.void));
const NAME = "purge";
const purgeCommand = Command.unlisted(Command.make(NAME, {}, () => Effect.void));
const removeCommand = Command.make("remove").pipe(labelled("danger"));
export const NOTES = [addCommand, listCommand] as const;

// EC-2: a list with a spread and a group.
export const notesCommand = Command.make("notes").pipe(
  Command.withDescription("Work with notes"),
  Command.withSubcommands([...NOTES, { group: "Danger", commands: [purgeCommand, removeCommand] }]),
);
