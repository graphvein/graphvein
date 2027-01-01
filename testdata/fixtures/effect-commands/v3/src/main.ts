import { Command, Options } from "@effect/cli";
import { Effect } from "effect";

const verbose = Options.boolean("verbose");
const runBuild = (_: { verbose: boolean }) => Effect.void;
const build = Command.make("build", { verbose }, runBuild);
const watch = Command.make("watch", {}, () => Effect.void).pipe(Command.withDescription("Build on every change"));
export const cliForge = Command.make("forge", {}, () => Effect.void).pipe(Command.withSubcommands([build, watch]));
export const run = Command.run(cliForge, { name: "Forge", version: "1.0.0" });
// The function of Effect 3 that starts another program is no command of ours.
