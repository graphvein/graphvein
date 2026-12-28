import { Schema } from "effect";
import { Entity } from "effect/cluster";
import { Rpc } from "effect/rpc";

const Increment = Rpc.make("Increment", { payload: { by: Schema.Number } });

export const Counter = Entity.make("Counter", [Increment, Rpc.make("Reset")]);
