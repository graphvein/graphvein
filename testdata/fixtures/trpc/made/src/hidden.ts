import { createTRPCClient, httpBatchLink } from "@trpc/client";

import type { Api as Outer, PatchedRouter } from "./root";

const links = [httpBatchLink({ url: "http://localhost/trpc" })];

export type Api = Outer;

// A type declared in the function hides the one of the module (TR-K8): the
// reader does not say which router it is.
export async function hidden() {
  type Api = PatchedRouter;
  const inner = createTRPCClient<Api>({ links });
  await inner.list.query();
}
