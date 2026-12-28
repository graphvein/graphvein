import { t } from "./trpc";

// JavaScript keeps the last value of a repeated key (TR-P1).
export const repeatRouter = t.router({
  item: t.procedure.query(() => "first"),
  // @ts-expect-error the key is written twice
  item: t.procedure.mutation(() => "last"),
});
