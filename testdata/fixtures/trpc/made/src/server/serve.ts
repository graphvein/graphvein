import type { AnyRouter } from "@trpc/server";
import { fetchRequestHandler } from "@trpc/server/adapters/fetch";
import { createHTTPServer } from "@trpc/server/adapters/standalone";

import { pub, t } from "../trpc";

const wrappedRouter = t.router({ wrapped: pub.query(() => 1) });
const optionsRouter = t.router({ options: pub.query(() => 2) });

// A function that serves the router it is given (TR-K9).
function serve(router: AnyRouter) {
  return (req: Request) => fetchRequestHandler({ endpoint: "/trpc", req, router });
}
export const GET = serve(wrappedRouter);

// The options in a const (TR-K9).
const options = { router: optionsRouter };
export const Server = () => createHTTPServer(options);
