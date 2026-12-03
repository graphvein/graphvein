// Rows CP-9 and CP-11 (T094): writes through an alias of a member, and
// the URL evaluator's in-file escape guard.
import { TBL, LIVE } from './table';
import * as tables from './table';
// CP-9: a nested object written through an alias of one of its members.
export function memberAlias() {
  const O = { inner: { method: 'POST' } };
  const a = O.inner;
  a.method = 'DELETE';
  return fetch('/t081-items', { method: O.inner.method });
}
export function memberAliasSpread() {
  const O = { inner: { method: 'POST' } };
  const a = O.inner;
  a.method = 'DELETE';
  return fetch('/t081-items', { ...O.inner });
}
export function deepAlias() {
  const O = { x: { y: { method: 'POST' } } };
  const b = O.x.y;
  b.method = 'PUT';
  return fetch('/t081-items', { method: O.x.y.method });
}
export function destructuredMember() {
  const O = { cfg: { inner: { method: 'POST' } } };
  const { inner } = O.cfg;
  inner.method = 'DELETE';
  return fetch('/t081-items', { method: O.cfg.inner.method });
}
export function destructuredWhole() {
  const O = { inner: { method: 'POST' } };
  const { inner } = O;
  inner.method = 'DELETE';
  return fetch('/t081-items', { method: O.inner.method });
}
function mutate(x: { method: string }) { x.method = 'PUT'; }
export function memberArgument() {
  const O = { inner: { method: 'POST' } };
  mutate(O.inner);
  return fetch('/t081-items', { ...O.inner });
}
export function spreadCopy() {
  const O = { inner: { method: 'POST' } };
  const c = { ...O };
  c.inner.method = 'DELETE';
  return fetch('/t081-items', { method: O.inner.method });
}
export function aliasChain() {
  const O = { inner: { method: 'POST' } };
  const a = O.inner;
  const b = a;
  b.method = 'PUT';
  return fetch('/t081-items', { method: O.inner.method });
}
export function harmlessAlias() {
  const O = { method: 'POST', headers: { accept: 'json' }, inner: { method: 'PUT' } };
  const h = O.headers;
  const m = O.inner.method;
  console.log(h, m, O.inner.method.length);
  return fetch('/t081-items', { method: O.method, headers: h });
}
export function harmlessInner() {
  const O = { inner: { method: 'PUT' } };
  const a = O.inner;
  console.log(a.method);
  return fetch('/t081-items', { method: O.inner.method });
}
// CP-11: URL pieces read from an object an in-file reference may write.
export function localWritten() {
  const P = { u: '/t081-items' };
  P.u = '/t081-url/a';
  return fetch(P.u);
}
export function localAssigned() {
  const P = { u: '/t081-items' };
  Object.assign(P, { u: '/t081-url/a' });
  return fetch(P.u);
}
function reset(t: { u: string }) { t.u = '/t081-url/a'; }
const T = { u: '/t081-items' };
reset(T);
export function modulePassed() { return fetch(T.u); }
const T3 = { u: '/t081-items' };
const t3 = T3;
t3.u = '/t081-url/a';
export function moduleAliased() { return fetch(T3.u); }
const T4 = { u: '/t081-items', set(v: string) { this.u = v; } };
T4.set('/t081-url/a');
export function moduleMethod() { return fetch(T4.u); }
const T5 = { inner: { u: '/t081-items' } };
const n5 = T5.inner;
n5.u = '/t081-url/a';
export function moduleMemberAlias() { return fetch(T5.inner.u); }
export const T6 = { u: '/t081-items' };
export function exported() { return fetch(T6.u); }
const T7 = { u: '/t081-items' };
export { T7 };
export function exportedLater() { return fetch(T7.u); }
// An object the defining module passes on, read here by name and by namespace.
export function imported() { return fetch(TBL.u); }
export function importedNamespace() { return fetch(tables.TBL.u); }
export function importedSafe() { return fetch(LIVE.u); }
export function harmlessAliasNoHeaders() { const O = { method: 'POST', headers: { accept: 'json' }, inner: { method: 'PUT' } }; const h = O.headers; const m = O.inner.method; console.log(h, m, O.inner.method.length); return fetch('/t081-items', { method: O.method }); }
