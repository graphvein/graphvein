import { Command } from "effect/cli";

// EC-5: a step of the repository.
export const labelled =
  (label: string) =>
  <C extends Command.Command.Any>(command: C): C =>
    Command.withShortDescription(command as never, label) as never;
