import { createTRPCClient, httpBatchLink } from "@trpc/client";

import type { OldMerged, OldRouter } from "./root";

const links = [httpBatchLink({ url: "http://localhost/trpc" })];
const nested = createTRPCClient<OldRouter>({ links });
const merged = createTRPCClient<OldMerged>({ links });

export async function calls() {
  await nested.top.run.query();
  await nested.nested.item.query();
  await nested.outer.deep.run.query();
  await nested.outer.mid.item.query();
  await merged.item.query();
  await merged.other.query();
  // Status server_unproven.
  await nested.nested.slow.run.query();
  await nested.outer.mid.slow.run.query();
  await merged.slow.run.query();
}
