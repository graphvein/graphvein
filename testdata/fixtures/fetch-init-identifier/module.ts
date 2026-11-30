// Row FI-1: init identifiers bound at the top level of the call's file.
const POST_INIT = { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' };
const PATCH_INIT = { method: 'PATCH', body: JSON.stringify({ a: 1 }) };
const DELETE_INIT = { method: 'delete' };
const NO_METHOD = { headers: { Accept: 'application/json' } };
const UNDEFINED_METHOD = { method: undefined, cache: 'no-store' };
const VERB = 'PUT';
const SPREAD_INIT = { ...POST_INIT, method: VERB };
const SPREAD_ONLY = { ...DELETE_INIT };
const NULL_BODY = { method: 'GET', body: null };
const READ = { method: 'POST' } as const;
export function post() { return fetch('/t085-items', POST_INIT); }
export function patch() { return fetch('/t085-items', PATCH_INIT); }
export function remove() { return window.fetch('/t085-items', DELETE_INIT); }
export function noMethod() { return globalThis.fetch('/t085-items', NO_METHOD); }
export function undefinedMethod() { return fetch('/t085-items', UNDEFINED_METHOD); }
export function spreadInit() { return fetch('/t085-items', SPREAD_INIT); }
export function spreadOnly() { return self.fetch('/t085-items', SPREAD_ONLY); }
export function nullBody() { return fetch('/t085-items', NULL_BODY); }
export function readAndSent() { console.log(READ.method, { ...READ }); return fetch('/t085-items', READ); }
export function later() { return fetch('/t085-items', LATER); }
const LATER = { method: 'PUT' };
// Row FI-D: the existing init rules.
export function inlineSpread() { return fetch('/t085-items', { ...PATCH_INIT }); }
export function inline() { return fetch('/t085-items', { method: 'POST' }); }
export function none() { return fetch('/t085-items'); }
export function called() { return fetch('/t085-items', makeInit()); }
function makeInit(): RequestInit { return { method: 'DELETE' }; }
