import { TRPCError } from "@trpc/server";

// The builder and the procedure's own function come from the caller.
export function audited(procedure: any, resolve: any) {
  return procedure.query(async (opts: any) => resolve(opts));
}

// One helper hands its arguments on to another.
export function named(procedure: any, resolve: any) {
  return audited(procedure, resolve);
}

// The helper looks for the login itself.
export function guarded(procedure: any, resolve: any) {
  return procedure.query(async (opts: any) => {
    if (!opts.ctx.session) throw new TRPCError({ code: "UNAUTHORIZED" });
    return resolve(opts);
  });
}
