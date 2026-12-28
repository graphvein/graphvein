import { base, router } from "./trpc";

export const clockRouter = router({ now: base.query(() => 1) });
