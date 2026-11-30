// Row CP-11 (T094): the defining module passes TBL to a function that
// writes it; LIVE is only exported.
function register(t: { u: string }) { t.u = '/t081-url/a'; }
export const TBL = { u: '/t081-items' };
register(TBL);
export const LIVE = { u: '/t081-items' };
