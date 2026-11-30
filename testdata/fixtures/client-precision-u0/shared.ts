// Row CP-8 (T094): tables an importing module passes on or aliases
// (escape-importer.ts), read here.
export const PASSED = { u: '/t081-items' };
export const ALIASED = { inner: { u: '/t081-items' } };
export const PLAIN = { u: '/t081-items', inner: { u: '/t081-items' } };
export const RECEIVER = { inner: { u: '/t081-items', set(v: string) { this.u = v; } } };
export const VIA_NS = { u: '/t081-items' };
export const UNTOUCHED = { u: '/t081-items' };
export function passedRead() { return fetch(PASSED.u); }
export function aliasedRead() { return fetch(ALIASED.inner.u); }
export function plainRead() { return fetch(PLAIN.u); }
export function plainInnerRead() { return fetch(PLAIN.inner.u); }
export function receiverRead() { return fetch(RECEIVER.inner.u); }
export function namespaceRead() { return fetch(VIA_NS.u); }
export function untouchedRead() { return fetch(UNTOUCHED.u); }
export const PRIM = '/t081-items';
export function primitiveRead() { return fetch(PRIM); }
