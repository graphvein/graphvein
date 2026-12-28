import { t } from "./trpc";

export const first = t.router({ one: t.procedure.query(() => 1) });
export const second = t.router({ two: t.procedure.query(() => 2) });
