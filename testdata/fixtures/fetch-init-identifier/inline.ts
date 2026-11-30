// Row FI-5 (T096 FIP): an inline or wrapper init with GET or HEAD and a body.
const HAS_BODY = { body: 'x' };
function get(path: string, o?: RequestInit) { return fetch(path, { method: 'GET', ...o }); }
export function inlineGetBody() { return fetch('/t085-items', { method: 'GET', body: 'x' }); }
export function inlineDefaultBody(data: unknown) { return fetch('/t085-items', { body: data as BodyInit }); }
export function inlineHeadBody() { return fetch('/t085-items', { method: 'head', body: '' }); }
export function inlineSpreadBody() { return fetch('/t085-items', { ...HAS_BODY }); }
export function inlineNullBody() { return fetch('/t085-items', { method: 'GET', body: null }); }
export function inlineUndefinedBody() { return fetch('/t085-items', { body: undefined }); }
export function inlinePostBody() { return fetch('/t085-items', { method: 'POST', body: 'x' }); }
export function wrapperBody() { return get('/t085-items', { body: 'x' }); }
export function wrapperNoBody() { return get('/t085-items', { cache: 'no-store' }); }
