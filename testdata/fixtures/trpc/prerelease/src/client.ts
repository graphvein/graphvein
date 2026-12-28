import { createTRPCClient, httpBatchLink } from "@trpc/client";

import type { betaRouter } from "./server";

const client = createTRPCClient<typeof betaRouter>({ links: [httpBatchLink({ url: "/trpc" })] });

export const item = () => client.group.item.query();
