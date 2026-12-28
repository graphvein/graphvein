import type { AnyProcedure, AnyRouter } from "@trpc/server";

import { pub, t } from "./trpc";

// Functions that make a router: each call has entries of its own (TR-K6).
// This file sorts after the file that calls them.
export function crudZ<P extends AnyProcedure>(list: P) {
  return t.router({ list, total: pub.query(() => 1) });
}
export function wrapZ<R extends AnyRouter>(sub: R) {
  return t.router({ sub });
}
export function joinZ<A extends AnyRouter, B extends AnyRouter>(a: A, b: B) {
  return t.mergeRouters(a, b);
}
