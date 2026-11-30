// Row CP-7 (T093): a name a parameter, for head or catch pattern declares
// shadows the outer binding of the name; reading it is unknown.
const O = { method: 'PUT' };
export function destructured({ O }: { O: RequestInit }) { return fetch('/t081-items', O); }
export const arrow = ({ O }: { O: RequestInit }) => fetch('/t081-items', O);
export function renamed({ a: O }: { a: RequestInit }) { return fetch('/t081-items', O); }
export function nested({ a: [O] }: { a: RequestInit[] }) { return fetch('/t081-items', O); }
export function arrayParam([O]: RequestInit[]) { return fetch('/t081-items', O); }
export function restParam(...O: RequestInit[]) { return fetch('/t081-items', { ...O[0] }); }
export function defaulted({ O = {} }: { O?: RequestInit }) { return fetch('/t081-items', O); }
export function forOf(xs: { O: RequestInit }[]) { for (const { O } of xs) { fetch('/t081-items', O); } }
export function catchPattern() { try { throw {}; } catch ({ O }) { return fetch('/t081-items', O); } }
export function spreadSource({ O }: { O: RequestInit }) { return fetch('/t081-items', { ...O }); }
export function memberRead({ O }: { O: RequestInit }) { return fetch('/t081-items', { method: O.method }); }
const method = 'PUT';
export function shorthand({ method }: { method: string }) { return fetch('/t081-items', { method }); }
const url = '/t081-items';
export function urlPattern({ url }: { url: string }) { return fetch(url, { method: 'POST' }); }
export function outer() { return fetch(url, O); }
