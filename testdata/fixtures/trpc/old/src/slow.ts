import { t } from "./trpc";

export const slowRouter = t.router({
  run: t.procedure.query(() => 1),
});
