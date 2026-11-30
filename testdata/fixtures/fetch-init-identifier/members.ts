// Rows FI-6 to FI-14 (T096 FIP): init members that make new Request throw.
const NAV = { method: 'POST', mode: 'navigate' };
const HEADERS = { 'Content-Type': 'application/json' };
const PAYLOAD = JSON.stringify({ a: 1 });
const controller = new AbortController();
export function windowNull() { return fetch('/t085-items', { method: 'POST', window: null }); }
export function windowUndefined() { return fetch('/t085-items', { method: 'POST', window: undefined }); }
export function windowObject() { return fetch('/t085-items', { method: 'POST', window: {} } as RequestInit); }
export function windowGlobal() { return fetch('/t085-items', { method: 'POST', window } as RequestInit); }
export function modeCors() { return fetch('/t085-items', { method: 'POST', mode: 'cors' }); }
export function modeNoCors() { return fetch('/t085-items', { method: 'POST', mode: 'no-cors' }); }
export function modeNoCorsPut() { return fetch('/t085-items', { method: 'PUT', mode: 'no-cors' }); }
export function modeNavigate() { return fetch('/t085-items', { mode: 'navigate' } as RequestInit); }
export function modeBogus() { return fetch('/t085-items', { method: 'POST', mode: 'bogus' } as RequestInit); }
export function modeUnknown(m: RequestMode) { return fetch('/t085-items', { method: 'POST', mode: m }); }
export function modeIdentifier() { return fetch('/t085-items', NAV as RequestInit); }
export function credentialsInclude() { return fetch('/t085-items', { method: 'POST', credentials: 'include' }); }
export function credentialsBogus() { return fetch('/t085-items', { method: 'POST', credentials: 'bogus' } as RequestInit); }
export function redirectManual() { return fetch('/t085-items', { method: 'POST', redirect: 'manual' }); }
export function redirectBogus() { return fetch('/t085-items', { method: 'POST', redirect: 'bogus' } as RequestInit); }
export function policyValid() { return fetch('/t085-items', { method: 'POST', referrerPolicy: 'no-referrer' }); }
export function policyBogus() { return fetch('/t085-items', { method: 'POST', referrerPolicy: 'x' } as RequestInit); }
export function priorityHigh() { return fetch('/t085-items', { method: 'POST', priority: 'high' } as RequestInit); }
export function priorityBogus() { return fetch('/t085-items', { method: 'POST', priority: 'urgent' } as RequestInit); }
export function cacheNoStore() { return fetch('/t085-items', { method: 'POST', cache: 'no-store' }); }
export function cacheOnlyIfCached() { return fetch('/t085-items', { method: 'POST', cache: 'only-if-cached' }); }
export function cacheOnlyIfCachedSameOrigin() { return fetch('/t085-items', { method: 'POST', cache: 'only-if-cached', mode: 'same-origin' }); }
export function cacheBogus() { return fetch('/t085-items', { method: 'POST', cache: 'bogus' } as RequestInit); }
export function referrerEmpty() { return fetch('/t085-items', { method: 'POST', referrer: '' }); }
export function referrerClient() { return fetch('/t085-items', { method: 'POST', referrer: 'about:client' }); }
export function referrerRelative() { return fetch('/t085-items', { method: 'POST', referrer: '/page' }); }
export function referrerAbsolute() { return fetch('/t085-items', { method: 'POST', referrer: 'https://other.example/' }); }
export function bodyString() { return fetch('/t085-items', { method: 'POST', body: 'x' }); }
export function bodyJSON(x: object) { return fetch('/t085-items', { method: 'POST', body: JSON.stringify(x) }); }
export function bodyForm() { return fetch('/t085-items', { method: 'POST', body: new FormData() }); }
export function bodyParams() { return fetch('/t085-items', { method: 'POST', body: new URLSearchParams({ a: '1' }) }); }
export function bodyTemplate(x: string) { return fetch('/t085-items', { method: 'POST', body: `${x}` }); }
export function bodyConst() { return fetch('/t085-items', { method: 'POST', body: PAYLOAD }); }
export function bodyUnknown(data: BodyInit) { return fetch('/t085-items', { method: 'POST', body: data }); }
export function bodyStream() { return fetch('/t085-items', { method: 'POST', body: new ReadableStream() }); }
export function bodyStreamHalf() { return fetch('/t085-items', { method: 'POST', body: new ReadableStream(), duplex: 'half' } as RequestInit); }
export function bodyStreamKeepalive() { return fetch('/t085-items', { method: 'POST', body: new ReadableStream(), duplex: 'half', keepalive: true } as RequestInit); }
export function bodySymbol() { return fetch('/t085-items', { method: 'POST', body: Symbol('x') } as unknown as RequestInit); }
export function bodyBoundBlob() { class Blob {} return fetch('/t085-items', { method: 'POST', body: new Blob() } as unknown as RequestInit); }
export function duplexHalf() { return fetch('/t085-items', { method: 'POST', body: 'x', duplex: 'half' } as RequestInit); }
export function duplexBogus() { return fetch('/t085-items', { method: 'POST', body: 'x', duplex: 'full' } as RequestInit); }
export function headersLiteral() { return fetch('/t085-items', { method: 'POST', headers: { 'Content-Type': 'application/json' } }); }
export function headersTemplate(t: string) { return fetch('/t085-items', { method: 'POST', headers: { Authorization: `Bearer ${t}` } }); }
export function headersBadName() { return fetch('/t085-items', { method: 'POST', headers: { 'Bad Name': 'x' } }); }
export function headersBadValue() { return fetch('/t085-items', { method: 'POST', headers: { a: 'x\ny' } }); }
export function headersNull() { return fetch('/t085-items', { method: 'POST', headers: null } as unknown as RequestInit); }
export function headersCall(make: () => HeadersInit) { return fetch('/t085-items', { method: 'POST', headers: make() }); }
export function headersObject() { return fetch('/t085-items', { method: 'POST', headers: new Headers({ a: '1' }) }); }
export function headersConst() { return fetch('/t085-items', { method: 'POST', headers: HEADERS }); }
export function headersArray() { return fetch('/t085-items', { method: 'POST', headers: [['a', '1']] }); }
export function signalNull() { return fetch('/t085-items', { method: 'POST', signal: null }); }
export function signalTimeout() { return fetch('/t085-items', { method: 'POST', signal: AbortSignal.timeout(1000) }); }
export function signalUnknown(_x: unknown, s?: AbortSignal) { return fetch('/t085-items', { method: 'POST', signal: s }); }
export function signalController() { return fetch('/t085-items', { method: 'POST', signal: controller.signal }); }
export function spreadUnknown(opts: RequestInit) { return fetch('/t085-items', { ...opts, method: 'POST' }); }
export function otherMembers() { return fetch('/t085-items', { method: 'POST', mode: 'no-cors', integrity: 'sha256-x', keepalive: true, body: 'x', dispatcher: 1 } as RequestInit); }
// Row FI-11 through two wrappers (found on umami: src/lib/fetch.ts): the
// wrapper's own JSON.stringify keeps its global reading when frozen.
function send(method: string, url: string, body?: string) { return fetch(url, { method, body }); }
function post(path: string, params: object = {}) { return send('POST', path, JSON.stringify(params)); }
export function nestedWrapper() { return post('/t085-items', { a: 1 }); }
export function signalString() { return fetch('/t085-items', { method: 'POST', signal: 'x' } as unknown as RequestInit); }
export function signalObject() { return fetch('/t085-items', { method: 'POST', signal: {} } as unknown as RequestInit); }
export function signalNumber() { return fetch('/t085-items', { method: 'POST', signal: 1 } as unknown as RequestInit); }
export function signalArrow() { return fetch('/t085-items', { method: 'POST', signal: () => {} } as unknown as RequestInit); }
