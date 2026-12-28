import { createTRPCClient, createTRPCUntypedClient, httpBatchLink } from "@trpc/client";
import type { AnyRouter } from "@trpc/server";

const links = [httpBatchLink({ url: "http://localhost/trpc" })];

// No router of the repository is named (status client_unproven).
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const loose = createTRPCClient<any>({ links });

export const untyped = createTRPCUntypedClient<AnyRouter>({ links });

export async function calls() {
  // @ts-ignore the client has no router type
  await loose.post.all.query();
  // Raw paths are not read (TR-U2).
  await untyped.query("post.all");
  await fetch("/trpc/post.all");
}
