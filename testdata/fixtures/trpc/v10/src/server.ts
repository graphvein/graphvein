import { initTRPC } from "@trpc/server";

const t = initTRPC.create();

export const okRouter = t.router({
  hello: t.procedure.query(() => "hello"),
  admin: t.router({ stop: t.procedure.mutation(() => true) }),
  phone: t.router({ call: t.procedure.query(() => "ringing") }),
});

// tRPC 10 accepts no plain object (TR-K3): the router throws when it is made.
export function brokenRouter() {
  return t.router({
    nested: { deep: t.procedure.query(() => 1) } as never,
    list: t.procedure.query(() => 1),
  });
}

export function plainRouter() {
  return t.router({
    // @ts-expect-error a plain object is no router in tRPC 10
    group: { item: t.procedure.query(() => 1) },
    list: t.procedure.query(() => 1),
  });
}

export type OkRouter = typeof okRouter;
