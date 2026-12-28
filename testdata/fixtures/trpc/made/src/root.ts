import type { TRPCRouterRecord } from "@trpc/server";

import { crudA, joinA, wrapA } from "./a-make";
import { audited, guarded, listUsers, never } from "./services";
import { pub, t } from "./trpc";
import { crudZ, joinZ, wrapZ } from "./z-make";

const getUsers = pub.query(() => listUsers());
const getPosts = pub.mutation(() => "posts");
const one = t.router({ one: pub.query(() => 1) });
const two = t.router({ two: pub.query(() => 2) });
const three = t.router({ three: pub.query(() => 3) });

// The helper runs its own function, not the one it is given (TR-K6).
function withGuard(guard: () => unknown) {
  return pub.query(() => guarded(guard));
}
// The helpers run the function they are given (TR-K6).
function withResolver(resolver: () => string) {
  return pub.query(resolver);
}
function withAudit(resolver: () => string) {
  return pub.query(() => resolver());
}

// tRPC accepts one procedure in two merged routers (TR-K7).
const health = pub.query(() => "health");
const shared = t.mergeRouters(t.router({ health, first: pub.query(() => 1) }), t.router({ health, second: pub.query(() => 2) }));

// Entries under a type assertion (TR-K1).
const postRecord = {
  all: pub.query(() => "all"),
  nested: { deep: pub.mutation(() => "deep") } satisfies TRPCRouterRecord,
} satisfies TRPCRouterRecord;
const fixedRecord = { getUsers } as const;

export const madeRouter = t.router({
  usersA: crudA(getUsers),
  postsA: crudA(getPosts),
  usersZ: crudZ(getUsers),
  postsZ: crudZ(getPosts),
  wrapA1: wrapA(one),
  wrapA2: wrapA(two),
  wrapZ1: wrapZ(one),
  wrapZ2: wrapZ(two),
  joinA1: joinA(one, two),
  joinA2: joinA(two, three),
  joinZ1: joinZ(one, two),
  joinZ2: joinZ(two, three),
  guard: withGuard(() => never()),
  direct: withResolver(() => audited()),
  audit: withAudit(() => audited()),
  shared,
  posts: postRecord,
  fixed: fixedRecord,
});

export type MadeRouter = typeof madeRouter;
// An alias of the alias (TR-K8).
export type Api = MadeRouter;

// A function may change the record it is given (TR-K1).
const patched = { list: pub.query(() => "before") };
function patch(record: { list: unknown }) {
  record.list = pub.query(() => "after");
}
patch(patched);
export const patchedRouter = t.router(patched);
export type PatchedRouter = typeof patchedRouter;
