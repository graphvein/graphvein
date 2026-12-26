export const viaRest = (...a: any[]) => a[0].nextUrl.searchParams.get('s');
export const viaDflt = (r: any, s = r.nextUrl.searchParams.get('s')) => s;
export const bodyRest = async (...a: any[]) => (await a[0].json()).s;
export async function q(r: Request) { return new URL(r.url).searchParams.get('s'); }
