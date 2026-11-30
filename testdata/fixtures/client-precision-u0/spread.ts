// Row CP-1: object values the fetch method evaluator reads.
const SAFE = { method: 'POST' };
const CFG = { method: 'PUT' };
export const SHARED = { method: 'POST' };
export function safe() { console.log(SAFE.method); return fetch('/t081-items', { ...SAFE }); }
export function sharedSpread() { return fetch('/t081-items', { ...SHARED }); }
export function written() {
  const o = { method: 'POST' };
  o.method = 'PUT';
  return fetch('/t081-items', { ...o });
}
export function aliased() {
  const o = { method: 'POST' };
  const a = o;
  a.method = 'DELETE';
  return fetch('/t081-items', { ...o });
}
export function thisWrite() {
  const o = { method: 'POST', flip: function () { this.method = 'DELETE'; } };
  o.flip();
  return fetch('/t081-items', { ...o });
}
export function assigned() {
  const o = { method: 'POST' };
  Object.assign(o, { method: 'PUT' });
  return fetch('/t081-items', { ...o });
}
export function passed(prepare: (x: object) => void) {
  const o = { method: 'POST' };
  prepare(o);
  return fetch('/t081-items', { ...o });
}
export function laterClosure() {
  const o = { method: 'POST' };
  const r = fetch('/t081-items', { ...o });
  setTimeout(() => { o.method = 'PUT'; });
  return r;
}
export function overridden() {
  const o = { method: 'POST' };
  o.method = 'PUT';
  return fetch('/t081-items', { ...o, method: 'DELETE' });
}
export function initArgument() {
  const o = { method: 'PUT' };
  fetch('/t081-items', o);
  return fetch('/t081-items', { ...o });
}
export function memberRead() { return fetch('/t081-items', { method: CFG.method }); }
export function memberWritten() {
  const c = { method: 'PUT' };
  c.method = 'DELETE';
  return fetch('/t081-items', { method: c.method });
}
function api(path: string, options: RequestInit) { return fetch(path, { ...options }); }
export function wrapped() {
  const o = { method: 'POST' };
  o.method = 'PUT';
  return api('/t081-items', { ...o });
}
// Row CP-8 (T093): importer.ts writes a member of URLS.
export const URLS = { a: '/t081-items' };
export function urlRead() { return fetch(URLS.a); }
