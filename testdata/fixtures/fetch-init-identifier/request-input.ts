// T111 Revision 4 (V-3, row FI-19): the default GET holds only for an input proven no Request object (a Request keeps its own method unless the init writes one).
const PAGE = 'http://page.example/t085-items';
const PATH = '/t085-items';
export function requestInput() { return fetch(new Request(PAGE, { method: 'DELETE' })); }
export function requestWithInit() { const form = new FormData(); const options = { method: 'POST', body: form }; return fetch(new Request(PAGE, options)); }
export function requestVariable() { const request = new Request(PAGE, { method: 'PUT' }); return fetch(request); }
export function requestHeadersInit() { return fetch(new Request(PAGE, { method: 'PATCH' }), { headers: { 'X-A': 'b' } }); }
export function requestUndefinedMethod() { return fetch(new Request(PAGE, { method: 'DELETE' }), { method: undefined }); }
export function parameterInput(input: RequestInfo) { return fetch(input); }
export function requestMethodInit() { return fetch(new Request(PAGE), { method: 'PUT' }); }
export function literalInput() { return fetch('/t085-items'); }
export function constInput() { return fetch(PATH, { headers: { 'X-A': 'b' } }); }
export function templateInput() { return fetch(`/t085-items?id=${Date.now()}`); }
export function wrapperString() { return parameterInput('/t085-items'); }
export function wrapperRequest() { return parameterInput(new Request(PAGE, { method: 'PUT' })); }
