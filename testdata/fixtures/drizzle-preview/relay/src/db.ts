// DR-K1: Alchemy runs drizzle-kit for this resource; there is no config file.
import * as Drizzle from "@alchemy.run/drizzle";
import { Effect } from "effect";

export const Database = Effect.gen(function* () {
  const schema = yield* Drizzle.Schema("RelaySchema", { schema: "./src/schema.ts", out: "./migrations/postgres", dialect: "postgres" });
  return schema.out;
});
