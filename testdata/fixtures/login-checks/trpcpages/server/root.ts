import { open, paying, router, signedIn } from "./trpc";

export const appRouter = router({
  seen: router({ list: signedIn.query(() => []), export: paying.mutation(() => "started") }),
  none: router({ health: open.query(() => "ok") }),
});
