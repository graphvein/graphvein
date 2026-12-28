import { createTRPCClient, httpBatchLink } from "@trpc/client";
import { createTRPCReact } from "@trpc/react-query";

import type { collideRouter } from "./collide";
import type { LazyRouter } from "./lazy";
import type { MixedRouter } from "./open";
import type { repeatRouter } from "./repeat";

const links = [httpBatchLink({ url: "http://localhost/trpc" })];

export const mixed = createTRPCReact<MixedRouter>();
const lazyClient = createTRPCClient<LazyRouter>({ links });
const repeated = createTRPCClient<typeof repeatRouter>({ links });
const collided = createTRPCClient<typeof collideRouter>({ links });

export function Use() {
  mixed.fine.useQuery();
  mixed.open.after.useQuery();
  // Status server_unproven: a spread may replace or add these.
  mixed.open.before.useQuery();
  mixed.open.added.useQuery();
  mixed.named.listed.useQuery();
  mixed.chosen.useQuery();
}

export async function calls() {
  await lazyClient.item.query();
  // @ts-expect-error the loader's type is hidden
  await lazyClient.two.one.query();
  await repeated.item.mutate();
  await collided.a.b.query();
  await collided.a.c.query();
}

// A let may hold another client later: nothing is claimed (TR-C3).
let current = lazyClient;
export function swap(next: typeof lazyClient) {
  current = next;
  return current.item.query();
}

// A parameter without a client type names nothing (TR-C3).
export function through(api: { item: { query(): unknown } }) {
  return api.item.query();
}

// A function that returns one of two clients (TR-C9).
export function choose(first: boolean) {
  if (first) {
    return createTRPCClient<LazyRouter>({ links });
  }
  return createTRPCClient<LazyRouter>({ links: [] });
}
export const chosen = () => choose(true).item.query();

// A spread after a key may replace it (TR-C9).
function bundle(more: object) {
  return { api: lazyClient, ...more };
}
export async function bundled() {
  const { api } = bundle({});
  await api.item.query();
}
