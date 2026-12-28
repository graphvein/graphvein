import { useQuery } from "@tanstack/react-query";

import { page, useTRPC } from ".";

// Names an object pattern exports, through a barrel (TR-C3).
export function Imported() {
  const trpc = useTRPC();
  const all = useQuery(trpc.stats.total.queryOptions());
  return <p>{all.status}</p>;
}

export async function prefetchImported() {
  void page.post.count.prefetch();
}
