import { RpcSchema } from "@effect/rpc";
import { Schema } from "effect";

export class GetOrder extends Schema.TaggedRequest<GetOrder>()("GetOrder", {
  payload: { id: Schema.String },
  success: Schema.String,
  failure: Schema.Never,
}) {}

export class WatchOrders extends Schema.TaggedRequest<WatchOrders>()("WatchOrders", {
  payload: {},
  success: RpcSchema.Stream({ success: Schema.String, failure: Schema.Never }),
  failure: Schema.Never,
}) {}

/** The name of the request is computed (ER-P5). */
const named = <Tag extends string>(tag: Tag) => Schema.TaggedRequest<any>()(tag, { payload: {}, success: Schema.String, failure: Schema.Never });
export class Hidden extends named("Hidden") {}
