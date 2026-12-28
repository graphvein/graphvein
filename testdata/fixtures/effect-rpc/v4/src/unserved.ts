import { Effect } from "effect";
import { Rpc, RpcGroup } from "effect/rpc";

export const Unserved = RpcGroup.make(Rpc.make("Unserved"));

const kept = () => Effect.void;

export const UnservedLive = Unserved.toLayer({ Unserved: kept });
export const UnservedOtherLive = Unserved.toLayer({ Unserved: () => Effect.void });
export const layers = [UnservedLive, UnservedOtherLive];
