import { fetchRequestHandler } from "@trpc/server/adapters/fetch";
import { appRouter, createContext } from "./trpc.ts";
export const handler = (req: Request) => fetchRequestHandler({ endpoint: "/trpc", req, router: appRouter, createContext });
