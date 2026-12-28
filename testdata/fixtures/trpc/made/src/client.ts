import { createTRPCClient, httpBatchLink } from "@trpc/client";

import { madeRouter, type Api } from "./root";

const links = [httpBatchLink({ url: "http://localhost/trpc" })];
const client = createTRPCClient<Api>({ links });
const caller = madeRouter.createCaller({});

export async function typed() {
  await client.postsA.list.mutate();
  await client.usersA.list.query();
  await client.wrapZ2.sub.two.query();
}

export async function called() {
  await caller.usersA.list();
  await caller.postsZ.list();
  await caller.usersZ.total();
  await caller.wrapA2.sub.two();
  await caller.joinA2.three();
  await caller.joinZ2.three();
  await caller.shared.health();
  await caller.shared.second();
  await caller.posts.nested.deep();
  await caller.fixed.getUsers();
  await caller.audit();
}
