import { createTRPCClient, httpBatchLink, type TRPCClient } from "@trpc/client";

import type { Api } from "../server/types";

export const client = createTRPCClient<Api>({
  links: [httpBatchLink({ url: "http://localhost:3000/trpc" })],
});

export async function run() {
  await client.post.all.query();
  await client.user.rename.mutate("new");
  await client.post.byId.query.call(null, { id: "1" });
  client.post.onAdd.subscribe(undefined, {});
}

// A function that returns a client (TR-C9).
export function createJobClient() {
  return createTRPCClient<Api>({ links: [httpBatchLink({ url: "http://jobs/trpc" })] });
}

let shared: ReturnType<typeof createJobClient> | null = null;

export function getJobClient() {
  if (!shared) {
    shared = createJobClient();
  }
  return shared;
}

export async function job() {
  await createJobClient().ping.query();
  await getJobClient().stats.total.query();
}

// A parameter with a client's type (TR-C8).
export async function rename(api: TRPCClient<Api>, name: string) {
  await api.user.rename.mutate(name);
}
