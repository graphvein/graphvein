// Rows QM-3, QM-4 and QM-D: URL objects against the page's location.
import axios from 'axios';
const api = axios.create({ baseURL: '/backend' });
const MEMORIES = '/t087/memories';
const HIDE_ENDPOINT = `/t087/hide`;
export function memories(flowId = 'f1', page = 1) {
  const baseUrl = MEMORIES;
  const url = new URL(baseUrl, window.location.origin);
  if (flowId) {
    url.searchParams.set('flow_id', flowId);
  }
  url.searchParams.set('page', String(page));
  return api.get(url.toString());
}
export function messages(memoryId = 'm1') {
  const baseUrl = `${MEMORIES}/${memoryId}/messages`;
  const url = new URL(baseUrl, window.location.origin);
  url.searchParams.set('size', '10');
  return api.get(url.toString());
}
export async function hide(accessToken = 't') {
  const url = new URL(HIDE_ENDPOINT, window.location.toString());
  url.searchParams.append('accessToken', accessToken);
  const hideMessageUrl = url.toString();
  await fetch(hideMessageUrl, { method: 'POST' });
}
export async function hideOptions(accessToken = 't') {
  const url = new URL(HIDE_ENDPOINT, window.location.toString());
  url.searchParams.append('accessToken', accessToken);
  const hideMessageUrl = url.toString();
  const options = {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ visible: false }),
  };
  await fetch(hideMessageUrl, options);
}
export function searchAndHash() {
  const u = new URL('/t087/items', location.href);
  u.search = '?a=1';
  u.hash = '#top';
  u.searchParams.delete('a');
  u.searchParams.sort();
  return fetch(u.href);
}
export function absolute() {
  const u = new URL('http://localhost:4000/t087/items');
  u.searchParams.set('a', '1');
  return fetch(u.href);
}
export function hrefBase() {
  const u = new URL('/t087/items', window.location.href);
  return fetch(u.toString());
}
export function globalLocation() {
  const u = new URL('/t087/items', globalThis.location.origin);
  return fetch(u.href);
}
export function documentBase() {
  const u = new URL('/t087/items', document.baseURI);
  return fetch(u.href);
}
export function relative() {
  const u = new URL('t087/items', window.location.origin);
  return fetch(u.href);
}
export function protocolRelative() {
  const u = new URL('//t087/items', window.location.origin);
  return fetch(u.href);
}
export function encoded() {
  const u = new URL('/t087/%69tems', window.location.origin);
  return fetch(u.href);
}
export function pathnameWrite() {
  const u = new URL('/t087/items', window.location.origin);
  u.pathname = '/t087/users';
  return fetch(u.href);
}
export function passed(register: (u: URL) => void = () => {}) {
  const u = new URL('/t087/items', window.location.origin);
  register(u);
  return fetch(u.href);
}
export function boundParams() {
  const u = new URL('/t087/items', window.location.origin);
  const sp = u.searchParams;
  sp.set('a', '1');
  return fetch(u.href);
}
export function queryInClosure() {
  const u = new URL('/t087/items', window.location.origin);
  const add = () => u.searchParams.set('a', '1');
  add();
  return fetch(u.href);
}
export function queryAfter() {
  const u = new URL('/t087/items', window.location.origin);
  const r = fetch(u.href);
  u.searchParams.set('a', '1');
  return r;
}
export function prefixed() {
  const u = new URL('/t087/items', window.location.origin);
  return fetch('/backend' + u.toString());
}
