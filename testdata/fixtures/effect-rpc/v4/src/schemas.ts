import { Schema } from "effect";

export const Names = Schema.Array(Schema.String);
export class User extends Schema.Class<User>("User")({ id: Schema.String }) {}
