// Row CP-10 (T094): a direct eval may write any object in reach.
const E = { method: 'POST' };
const EU = { u: '/t081-items' };
export function evalWrite() {
  eval("E.method = 'DELETE'; EU.u = '/t081-url/a'");
  return fetch('/t081-items', { ...E });
}
export function evalURL() { return fetch(EU.u); }
export function evalInit() { return fetch('/t081-items', E); }
