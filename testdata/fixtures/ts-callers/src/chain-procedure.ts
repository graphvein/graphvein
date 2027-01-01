import { initTRPC } from "@trpc/server";
import { fetchRequestHandler } from "@trpc/server/adapters/fetch";
import { helper, log } from "./chain-helpers";

const t = initTRPC.create();

// The whole chain builds one procedure.
export const pages = t.router({
  list: t.procedure
    .use(async ({ next }) => {
      log(); // procedure list
      return next();
    })
    .query(() => {
      helper(); // procedure list
    }),
});

export const serve = (req: Request): Promise<Response> => fetchRequestHandler({ endpoint: "/rpc", req, router: pages });
