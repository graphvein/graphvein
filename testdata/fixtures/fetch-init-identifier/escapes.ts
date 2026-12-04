// Row CP-1's guard for the bound values rows FI-11, FI-13 and FI-15 read (T111 Revision 1).
function mutate(h: Record<string, string>) { h['bad name'] = 'v'; }
function keep(_v: unknown) {}
export const EXPORTED_HEADERS = { 'X-A': 'b' };
export function letMemberWrite() { let headers: Record<string, string> = { 'X-A': 'b' }; headers['bad name'] = 'v'; return fetch('/t085-items', { method: 'POST', headers }); }
export function letAssign() { let headers = { 'X-A': 'b' }; Object.assign(headers, { 'bad name': 'v' }); return fetch('/t085-items', { method: 'POST', headers }); }
export function letPassed() { let headers = { 'X-A': 'b' }; mutate(headers); return fetch('/t085-items', { method: 'POST', headers }); }
export function letValueWrite() { let headers: Record<string, string> = { 'X-A': 'b' }; headers['X-A'] = 'a\nb'; return fetch('/t085-items', { method: 'POST', headers }); }
export function letBodyObject() { let body: any = { a: 1 }; body.toString = () => { throw 1; }; return fetch('/t085-items', { method: 'POST', body }); }
export function constMemberWrite() { const headers: Record<string, string> = { 'X-A': 'b' }; headers['bad name'] = 'v'; return fetch('/t085-items', { method: 'POST', headers }); }
export function constAssign() { const headers = { 'X-A': 'b' }; Object.assign(headers, { 'bad name': 'v' }); return fetch('/t085-items', { method: 'POST', headers }); }
export function constPassed() { const headers = { 'X-A': 'b' }; mutate(headers); return fetch('/t085-items', { method: 'POST', headers }); }
export function constValueWrite() { const headers: Record<string, string> = { 'X-A': 'b' }; headers['X-A'] = 'a\nb'; return fetch('/t085-items', { method: 'POST', headers: headers }); }
export function constBodyObject() { const body: any = { a: 1 }; body.toString = () => { throw 1; }; return fetch('/t085-items', { method: 'POST', body }); }
export function constBodyAlias() { const inner: any = { a: 1 }; const body = inner; inner.toString = () => { throw 1; }; return fetch('/t085-items', { method: 'POST', body }); }
export function exportedHeaders() { return fetch('/t085-items', { method: 'POST', headers: EXPORTED_HEADERS }); }
export function headersAppend() { const headers = new Headers(); headers.append('X-A', 'b'); return fetch('/t085-items', { method: 'POST', headers }); }
export function headersMemberRead() { const headers = { 'X-A': 'b' }; keep(headers['X-A'].length); return fetch('/t085-items', { method: 'POST', headers }); }
export function headersTwoFetches() { const headers = { 'X-A': 'b' }; fetch('/t085-items', { method: 'POST', headers }); return fetch('/t085-items', { method: 'POST', headers }); }
export function stringBodyPassed(x: object) { const body = JSON.stringify(x); keep(body); return fetch('/t085-items', { method: 'PUT', body }); }
export function letTemplatePassed(x: string) { let body = `${x}`; keep(body); return fetch('/t085-items', { method: 'PUT', body }); }
export function varHeaders() { var headers = { 'X-A': 'b' }; return fetch('/t085-items', { method: 'POST', headers }); }
export function letWithoutInitializer() { let body; body = 'x'; return fetch('/t085-items', { method: 'PUT', body }); }
export function letInSwitchCase(k: unknown) { switch (typeof k) { default: let body = JSON.stringify(k); return fetch('/t085-items', { method: 'PUT', body }); } }
export function formDataAppend(file: Blob) { const form = new FormData(); form.append('file', file); return fetch('/t085-items', { body: form, method: 'POST' }); }
