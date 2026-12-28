import { createTRPCClient, httpBatchLink } from "@trpc/client";

import type { AppRouter } from "@fixture/api/types/server/root";

const client = createTRPCClient<AppRouter>({ links: [httpBatchLink({ url: "/trpc" })] });

export const greet = () => client.greet.query();
