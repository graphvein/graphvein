import { Effect, Schema } from "effect";
import * as McpSchema from "effect/ai/McpSchema";
import * as Tool from "effect/ai/Tool";
import * as Toolkit from "effect/ai/Toolkit";

const shared = { success: Schema.String };
const SAVE = "note_save";
const FindTool = Tool.make("note_find", { ...shared, description: "Find notes" })
  .annotate(Tool.Readonly, true)
  .annotate(Tool.Destructive, false);
const SaveTool = Tool.make(SAVE, { ...shared, parameters: Schema.Struct({ text: Schema.String }) });
// A function that writes the hints: they are not read, the tool is.
const safe = <T extends Tool.Any>(tool: T): T => tool.annotate(Tool.Destructive, false).annotate(Tool.OpenWorld, false) as T;
const DropTool = safe(Tool.make("note_drop", shared).annotate(Tool.Destructive, true));
const ADMIN = [DropTool] as const;

export const NotesToolkit = Toolkit.make(FindTool, SaveTool, ...ADMIN);
export const ClockToolkit = Toolkit.make(Tool.make("clock_now", shared));
// ET-4: offered to some clients only, by the tool, a function or the set.
const forNewClients = <T extends Tool.Any>(tool: T): T => tool.annotate(McpSchema.EnabledWhen, (client) => client.protocolVersion > "2025") as T;
const someClients = Tool.make("beta_own", shared).annotate(McpSchema.EnabledWhen, () => true);
export const BetaToolkit = Toolkit.make(someClients, forNewClients(Tool.make("beta_function", shared)));
export const BetaLive = BetaToolkit.toLayer({ beta_own: () => Effect.succeed("b"), beta_function: () => Effect.succeed("b") });
export const ExtraToolkit = Toolkit.make(Tool.make("extra", shared));
export const ExtraLive = ExtraToolkit.toLayer({ extra: () => Effect.succeed("e") });
// ET-D: in no server.
// ET-D: a name that is put together.
export const NamedTool = Tool.make(`idle_${process.pid}`, shared);
export const IdleToolkit = Toolkit.make(Tool.make("idle", shared));

function findNotes() {
  return Effect.succeed("found");
}
export const NotesLive = NotesToolkit.toLayer({
  note_find: findNotes,
  note_save: () => Effect.succeed("saved"),
  note_drop: () => Effect.succeed("dropped"),
});
export const ClockLive = ClockToolkit.toLayer(Effect.succeed({ clock_now: () => Effect.succeed("now") }));
