import { createNextApiHandler } from "@trpc/server/adapters/next";
import { appRouter } from "../../../root";
import { createContext } from "../../../trpc";

export default createNextApiHandler({ router: appRouter, createContext });
