import * as RpcGroup from "@effect/rpc/RpcGroup";
import { FolderRpcs, UserRpcs } from "./domain";

export const Rpcs = RpcGroup.make().merge(UserRpcs, FolderRpcs);
