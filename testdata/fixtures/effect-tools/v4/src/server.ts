import { Effect, Layer } from "effect";
import * as McpServer from "effect/ai/McpServer";
import * as Toolkit from "effect/ai/Toolkit";
import { BetaLive, BetaToolkit, ClockLive, ClockToolkit, ExtraLive, ExtraToolkit, NotesLive, NotesToolkit } from "./tools";

// ET-3: a function of the repository that registers what it is given.
const compact = <T extends Toolkit.Any>(toolkit: T): T => Toolkit.make(...Object.values(toolkit.tools)) as never;
const registered = (toolkit: Toolkit.Any) => Layer.effectDiscard(McpServer.registerToolkit(compact(toolkit) as never));

// ET-1: only a setting leaves it out.
const Extra = McpServer.toolkit(ExtraToolkit).pipe(Layer.provide(ExtraLive));
const Optional = process.env.GRAPHVEIN_FIXTURE_PLAIN ? Layer.empty : Extra;

export const toolLayers = Layer.mergeAll(
  McpServer.toolkit(NotesToolkit).pipe(Layer.provide(NotesLive)),
  registered(ClockToolkit).pipe(Layer.provide(ClockLive)),
  McpServer.toolkit(BetaToolkit).pipe(Layer.provide(BetaLive)),
  Optional,
);
export const main = Effect.void;
