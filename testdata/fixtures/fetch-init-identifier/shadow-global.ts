// T111 Revision 4 (V-4): the file gives a global the rows read by name another value (a global object property assignment, Object.assign on globalThis, a top-level var), so every claim relying on that global is refused.
class Stream { constructor() { return Object.assign(new ReadableStream(), { append() {}, set() {} }); } }
globalThis.FormData = Stream as unknown as typeof FormData;
(window as unknown as Record<string, unknown>)['URLSearchParams'] = Stream;
Object.assign(globalThis, { Headers: class { constructor() { return { [Symbol.iterator]: () => { throw new TypeError('not iterable'); } }; } } });
var String = (_v: unknown) => new ReadableStream();
export function assignedFormData() { const form = new FormData(); form.append('k', 'v'); return fetch('/t085-items', { method: 'POST', body: form }); }
export function subscriptParams() { const query = new URLSearchParams(); const options = { method: 'PUT', body: query }; return fetch('/t085-items', options); }
export function assignedHeaders() { return fetch('/t085-items', { method: 'PATCH', headers: new Headers() }); }
export function varString() { return fetch('/t085-items', { method: 'DELETE', body: String(1) as unknown as BodyInit }); }
