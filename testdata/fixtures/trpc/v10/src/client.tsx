import { createTRPCProxyClient, httpBatchLink } from "@trpc/client";
import { createTRPCNext } from "@trpc/next";
import { createServerSideHelpers } from "@trpc/react-query/server";

import { okRouter, type OkRouter } from "./server";

export const proxy = createTRPCProxyClient<OkRouter>({ links: [httpBatchLink({ url: "http://localhost/trpc" })] });

export const trpc = createTRPCNext<OkRouter>({
  config: () => ({ links: [httpBatchLink({ url: "http://localhost/trpc" })] }),
});

export async function run() {
  await proxy.hello.query();
  await proxy.admin.stop.mutate();
}

export function Page() {
  const hello = trpc.hello.useQuery();
  const utils = trpc.useContext();
  void utils.hello.prefetch();
  return <p>{hello.data}</p>;
}

export async function props() {
  const helpers = createServerSideHelpers({ router: okRouter, ctx: {} });
  await helpers.hello.prefetch();
}

// tRPC 10 reads a caller's last name as a key, also call (TR-C6).
export async function ring() {
  await okRouter.createCaller({}).phone.call();
}
