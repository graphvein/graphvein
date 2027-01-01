import { router, pDev, pGuest, pMode, pMode2, pMode3, pAuth, pAuth2, pStore, sStore, pStoreRead, pTrace, pTraceCatch, pTraceAsync, sPlain } from "./trpc";
export const appRouter = router({
 pDev: pDev.query(() => 1),
 pGuest: pGuest.query(() => 1),
 pMode: pMode.query(() => 1),
 pMode2: pMode2.query(() => 1),
 pMode3: pMode3.query(() => 1),
 pAuth: pAuth.query(() => 1),
 pAuth2: pAuth2.query(() => 1),
 pStore: pStore.query(() => 1),
 sStore: sStore.query(() => 1),
 pStoreRead: pStoreRead.query(() => 1),
 pTrace: pTrace.query(() => 1),
 pTraceCatch: pTraceCatch.query(() => 1),
 pTraceAsync: pTraceAsync.query(() => 1),
 sPlain: sPlain.query(() => 1),
});
