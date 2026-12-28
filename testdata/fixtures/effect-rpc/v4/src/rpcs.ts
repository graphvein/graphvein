import { Schema } from "effect";
import { Rpc, RpcGroup, RpcSchema } from "effect/rpc";
import { Names, User } from "./schemas";
import { METHODS, PING } from "./tags";

const UsersGet = Rpc.make(METHODS.usersGet, { payload: { id: Schema.String }, success: User });
const UsersWatch = Rpc.make(METHODS.usersWatch, { success: RpcSchema.Stream(Names, Schema.Never) });

export class Ping extends Rpc.make(PING) {}

export class Users extends RpcGroup.make(UsersGet, UsersWatch, Ping, Rpc.make("ListUsers", { success: Names })) {}

export const Files = RpcGroup.make(
  Rpc.make(METHODS.filesRead, { success: Schema.String, stream: true }),
  Rpc.make(METHODS.filesWrite, { payload: { path: Schema.String } }).setSuccess(Schema.Number),
);

export const All = Users.merge(Files);
export const Slim = All.omit(PING, "ListUsers").add(Rpc.make("Extra"));
export const Admin = Files.prefix("admin.");
// The second procedure of a name replaces the first.
export const Twice = RpcGroup.make(Rpc.make("Same", { success: Schema.String }), Rpc.make("Same", { success: Schema.Number }).prefix(""));

const options = { success: Schema.String };
export const Unnamed = RpcGroup.make(Rpc.make("Mystery", { ...options }));
