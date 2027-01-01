import { TRPCError } from "@trpc/server";
import { router, open, user, pFlag, pFlagNeg, pCfg, pSettings, pSwallow, pSwallow2, pIgnored, pLogs, pIgnoredErr, pRate, pNoAwait, pVoid, pPlan, pShare, pEnv, pInput, pTenant, pAfter, pSentry, sSentry, pReturnErr, pFinally, pType, pAnon, pBase, pCsrf } from "./trpc";
import { deflt, obj, optional, flagged, eats, pick, pick2, crud, never } from "./make";
import { assertFound } from "./helpers";
import { db } from "./outside";
const procs: any = { open, user };
const kinds: any = [open, user];
let later: any = open; if (process.env.S) later = user;
const chk = ({ ctx }: any) => { if (!ctx.session) throw new TRPCError({ code: "UNAUTHORIZED" }); return 1; };
export const appRouter = router({
 mw: router({ pFlag: pFlag.query(() => 1), pFlagNeg: pFlagNeg.query(() => 1), pCfg: pCfg.query(() => 1), pSettings: pSettings.query(() => 1), pSwallow: pSwallow.query(() => 1), pSwallow2: pSwallow2.query(() => 1), pIgnored: pIgnored.query(() => 1), pLogs: pLogs.query(() => 1), pIgnoredErr: pIgnoredErr.query(() => 1), pRate: pRate.query(() => 1), pNoAwait: pNoAwait.query(() => 1), pVoid: pVoid.query(() => 1), pPlan: pPlan.query(() => 1), pShare: pShare.query(() => 1), pEnv: pEnv.query(() => 1), pInput: pInput.query(() => 1), pTenant: pTenant.query(() => 1), pAfter: pAfter.query(() => 1), pSentry: pSentry.query(() => 1), sSentry: sSentry.query(() => 1), pReturnErr: pReturnErr.query(() => 1), pFinally: pFinally.query(() => 1), pType: pType.query(() => 1), pAnon: pAnon.query(() => 1), pBase: pBase.query(() => 1), pCsrf: pCsrf.query(() => 1) }),
 x: router({
  pDefault: deflt(() => 1), sDefault: deflt(() => 1, user),
  pObj: obj({ proc: open, resolve: () => 1 }), sObj: obj({ proc: user, resolve: () => 1 }),
  pOptional: optional(open, () => 1, { auth: false }), sOptional: optional(open, () => 1, { auth: true }), pOptional2: optional(open, () => 1, {}),
  pFlagged: flagged(open, false), sFlagged: flagged(open, true),
  pEats: eats(open, chk), pNever: never(open, chk),
  pPick: pick(false).query(() => 1), sPick: pick(true).query(() => 1), pPick2: pick2(false).query(() => 1), sPick2: pick2(true).query(() => 1),
  pMember: procs.open.query(() => 1), sMember: procs.user.query(() => 1), pIndex: kinds[0].query(() => 1), sIndex: kinds[1].query(() => 1),
  pDyn: procs[process.env.K as string].query(() => 1), pLater: later.query(() => 1),
  pConcat: open.unstable_concat(open).query(() => 1), sConcat: open.unstable_concat(user).query(() => 1), pConcat2: open.concat(pick(false)).query(() => 1),
  pFound: open.query(async ({ ctx }) => assertFound(await db.item.findFirst({ where: { userId: ctx.session?.user?.id } }))),
  sTwice: user.use(({ next }) => next()).input({} as any).query(() => 1),
 }),
 pCrud: router(crud(open)), sCrud: router(crud(user)),
});
export type AppRouter = typeof appRouter;
