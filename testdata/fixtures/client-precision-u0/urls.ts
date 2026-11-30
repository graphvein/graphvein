// Row CP-4: URL-object proofs read the whole declaring block.
export function proven() {
  const u = new URL('/t081-url/a', 'http://localhost:4000');
  return fetch(u.href);
}
export function loopWrite() {
  const u = new URL('/t081-url/a', 'http://localhost:4000');
  for (const p of ['/t081-url/b']) {
    fetch(u.href);
    u.pathname = p;
  }
}
export function hoistedAfter() {
  const u = new URL('/t081-url/a', 'http://localhost:4000');
  move();
  const r = fetch(u.href);
  function move() { u.pathname = '/t081-url/b'; }
  return r;
}
export function hoistedBefore() {
  function move() { u.pathname = '/t081-url/b'; }
  const u = new URL('/t081-url/a', 'http://localhost:4000');
  move();
  return fetch(u.href);
}
export function shorthand(register: (x: object) => void) {
  const u = new URL('/t081-url/a', 'http://localhost:4000');
  const r = fetch(u.href);
  register({ u });
  return r;
}
export const SHARED_URL = new URL('/t081-url/a', 'http://localhost:4000');
export function exported() { return fetch(SHARED_URL.href); }
export function twoReads() {
  const u = new URL('/t081-url/a', 'http://localhost:4000');
  fetch(u.href);
  return fetch(u.toString());
}
export function otherBinding() {
  const u = new URL('/t081-url/a', 'http://localhost:4000');
  const r = fetch(u.href);
  function other(u: URL) { u.pathname = '/t081-url/b'; }
  other(new URL('http://localhost:4000'));
  return r;
}
export function hostDirect() {
  const u = new URL('/t081-url/a', 'http://localhost:4000');
  u.host = 'example.com';
  return fetch(u.href);
}
export function hostNested() {
  const u = new URL('/t081-url/a', 'http://localhost:4000');
  const go = () => fetch(u.href);
  u.host = 'example.com';
  return go();
}
