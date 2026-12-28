import { t } from "./trpc";

const one = t.router({ item: t.procedure.query(() => 1), left: t.procedure.query(() => 1) });
const two = t.router({ item: t.procedure.query(() => 2), right: t.procedure.query(() => 2) });

// The key repeats with another value: tRPC throws (TR-P1).
export const mergedRouter = t.mergeRouters(one, two);
