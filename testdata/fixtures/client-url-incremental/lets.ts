// Rows QM-1 and QM-D: `let` bindings whose writes append a query.
const flag = Date.now() > 0;
export function queryPush() {
  let url = `/t087/items`;
  const queryParams: string[] = [];
  if (flag) {
    queryParams.push(`page=${1}`);
  }
  if (queryParams.length > 0) {
    url += `?${queryParams.join('&')}`;
  }
  return fetch(url);
}
export function ampersand(skip = 0, search = 'a') {
  let url = `/t087/users?skip=${skip}`;
  if (search) {
    url += `&search=${encodeURIComponent(search)}`;
  }
  return fetch(url);
}
const buildPath = (id: string) => `/t087/build/${id}/flow`;
export function rebuild(id = 'f1') {
  let buildUrl = buildPath(id);
  const queryParams = new URLSearchParams();
  queryParams.append('log', 'true');
  if (queryParams.toString()) {
    buildUrl = `${buildUrl}?${queryParams.toString()}`;
  }
  return fetch(buildUrl, { method: 'POST' });
}
export function plus(page = 2) {
  let u = '/t087/items';
  u = u + '?page=' + page;
  return fetch(u);
}
export function unwritten() {
  let u = '/t087/items';
  return fetch(u);
}
export function pathSuffix() {
  let url = '/t087/items';
  url += '/x';
  return fetch(url);
}
export function noQuestion() {
  let url = '/t087/items';
  url += '&a=1';
  return fetch(url);
}
export function replaced(other = '/t087/users') {
  let url = '/t087/items';
  url = other;
  return fetch(url);
}
export function inLoop() {
  let url = '/t087/items';
  for (const k of ['a']) {
    url += `?${k}`;
  }
  return fetch(url);
}
export function inClosure() {
  let url = '/t087/items';
  const add = () => { url += '/x'; };
  add();
  return fetch(url);
}
export function hoisted() {
  let url = '/t087/items';
  move();
  return fetch(url);
  function move() { url += '?a'; }
}
export function afterCall() {
  let url = '/t087/items';
  const r = fetch(url);
  url += '?b';
  return r;
}
export function varBinding() {
  var url = '/t087/items';
  url += '?a';
  return fetch(url);
}
export function nestedRead() {
  let url = '/t087/items';
  url += '?a';
  const go = () => fetch(url);
  return go();
}
export function otherOperator() {
  let url = '/t087/items';
  url ||= '/t087/users';
  return fetch(url);
}
export function dynamicSuffix(extra = '/x') {
  let url = '/t087/items';
  url += extra;
  return fetch(url);
}
