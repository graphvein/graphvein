import { Rpc, RpcGroup, RpcSchema } from "@effect/rpc";
import { Schema } from "effect";

export class UserRpcs extends RpcGroup.make(
  Rpc.make("UserUpdate", { payload: { name: Schema.String }, success: Schema.String }),
  Rpc.make("users.get", { payload: { id: Schema.String } }),
  Rpc.make("users.list.all", { success: RpcSchema.Stream({ success: Schema.String, failure: Schema.Never }) }),
) {}

export const FolderRpcs = RpcGroup.make(Rpc.make("FolderDelete"));
