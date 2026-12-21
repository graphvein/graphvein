// Row DO-D: forms the rows do not admit; each wrapper stays unadmitted.
const ITEMS = '/t125-do-items';
let KEY = 'X-T125-Late';
function log(o: unknown) { return o; }

async function bare(url: string, options?: { method?: string }) {
  const { method = 'GET' } = options as { method?: string };
  const init = { method };
  return fetch(url, init);
}
async function renamed(url: string, options?: { method?: string }) {
  const { method: verb = 'GET' } = options || {};
  const init = { method: verb };
  return fetch(url, init);
}
async function methodWrite(url: string, options?: { method?: string }) {
  const { method = 'GET' } = options || {};
  const init: RequestInit = { method };
  init.method = 'POST';
  return fetch(url, init);
}
async function elseWrite(url: string, options?: { method?: string; data?: unknown }) {
  const { method = 'GET', data } = options || {};
  const init: RequestInit = { method };
  if (data) {
    init.body = JSON.stringify(data);
  } else {
    init.body = undefined;
  }
  return fetch(url, init);
}
async function loopWrite(url: string, options?: { method?: string }) {
  const { method = 'GET' } = options || {};
  const init: RequestInit = { method };
  for (const k of ['a']) {
    init.cache = 'no-store';
  }
  return fetch(url, init);
}
async function escaped(url: string, options?: { method?: string }) {
  const { method = 'GET' } = options || {};
  const init: RequestInit = { method };
  log(init);
  return fetch(url, init);
}
async function closureWrite(url: string, options?: { method?: string }) {
  const { method = 'GET' } = options || {};
  const init: RequestInit = { method };
  const later = () => { init.mode = 'cors'; };
  later();
  return fetch(url, init);
}
async function lateWrite(url: string, options?: { method?: string }) {
  const { method = 'GET' } = options || {};
  const init: RequestInit = { method };
  const response = fetch(url, init);
  init.mode = 'cors';
  return response;
}
async function unknownKey(url: string, options?: { method?: string }) {
  const { method = 'GET' } = options || {};
  const headers: Record<string, string> = {};
  headers[KEY] = '1';
  const init: RequestInit = { method };
  init.headers = headers;
  return fetch(url, init);
}
async function twoHolders(url: string, options?: { method?: string }) {
  const { method = 'GET' } = options || {};
  const headers: Record<string, string> = {};
  const init: RequestInit = { method };
  const copy: RequestInit = {};
  init.headers = headers;
  copy.headers = headers;
  return fetch(url, init);
}

export function viaBare() { return bare(ITEMS, { method: 'POST' }); }
export function viaRenamed() { return renamed(ITEMS, { method: 'POST' }); }
export function viaMethodWrite() { return methodWrite(ITEMS); }
export function viaElseWrite() { return elseWrite(ITEMS, { method: 'POST', data: 1 }); }
export function viaLoopWrite() { return loopWrite(ITEMS, { method: 'PUT' }); }
export function viaEscaped() { return escaped(ITEMS, { method: 'PUT' }); }
export function viaClosureWrite() { return closureWrite(ITEMS, { method: 'PATCH' }); }
export function viaLateWrite() { return lateWrite(ITEMS, { method: 'PATCH' }); }
export function viaUnknownKey() { KEY = 'X-T125-Other'; return unknownKey(ITEMS, { method: 'DELETE' }); }
export function viaTwoHolders() { return twoHolders(ITEMS, { method: 'DELETE' }); }
