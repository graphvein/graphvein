import { fetchRequestHandler } from "@trpc/server/adapters/fetch";

import { createRouter, publicProcedure } from "./trpc";

// No client is typed with this router; the adapter serves it (TR-K9).
const internalRouter = createRouter({
  flush: publicProcedure.mutation(() => "flushed"),
});

export function handle(req: Request) {
  return fetchRequestHandler({
    endpoint: "/internal",
    req,
    router: internalRouter,
    createContext: () => ({ user: null }),
  });
}
