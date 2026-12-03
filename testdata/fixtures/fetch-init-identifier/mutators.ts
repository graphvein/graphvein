// Row FI-17: a FormData or URLSearchParams body filled by its built-in mutators (T111 Part B Revision 2).
function keep(_v: unknown) {}
const MODULE_FORM = new FormData();
MODULE_FORM.append('a', 'b');
export const EXPORTED_FORM = new FormData();
export function formAppend(file: Blob) { const form = new FormData(); form.append('file', file); return fetch('/t085-items', { body: form, method: 'POST' }); }
export function formSetDelete() { const form = new FormData(); form.set('a', '1'); form.delete('b'); return fetch('/t085-items', { method: 'PUT', body: form }); }
export function paramsAll() { const params = new URLSearchParams(); params.append('a', '1'); params.set('b', '2'); params.delete('a'); return fetch('/t085-items', { method: 'PATCH', body: params }); }
export function letForm() { let form = new FormData(); form.append('a', 'b'); return fetch('/t085-items', { method: 'DELETE', body: form }); }
export function afterFetch() { const form = new FormData(); const sent = fetch('/t085-items', { method: 'POST', body: form }); form.append('late', 'x'); return sent; }
export function closureStatement() { const params = new URLSearchParams(); ['1', '2'].forEach((v) => { params.append('n', v); }); return fetch('/t085-items', { method: 'PUT', body: params }); }
export function noParentheses() { const form = new FormData; form.append('a', 'b'); return fetch('/t085-items', { method: 'POST', body: form }); }
export function moduleForm() { return fetch('/t085-items', { method: 'POST', body: MODULE_FORM }); }
export function letShorthand() { let body = new URLSearchParams(); body.set('q', '1'); return fetch('/t085-items', { method: 'POST', body }); }
export function headersSet() { const headers = new Headers(); headers.set('X-A', 'b'); return fetch('/t085-items', { method: 'POST', headers }); }
export function formThreeArguments() { const form = new FormData(); form.append('f', 'v', 'name.txt'); return fetch('/t085-items', { method: 'POST', body: form }); }
export function formThreeArgumentsBlob() { const form = new FormData(); form.append('f', new Blob(['x']), 'name.txt'); return fetch('/t085-items', { method: 'POST', body: form }); }
export function formAlias() { const form = new FormData(); const alias = form; alias.append('a', 'b'); return fetch('/t085-items', { method: 'POST', body: form }); }
export function formPassed() { const form = new FormData(); keep(form); return fetch('/t085-items', { method: 'POST', body: form }); }
export function formPrototype() { const form = new FormData(); Object.setPrototypeOf(form, { async *[Symbol.asyncIterator]() { yield new Uint8Array(1); } }); return fetch('/t085-items', { method: 'POST', body: form }); }
export function formMemberWrite() { const form: any = new FormData(); form.extra = 1; return fetch('/t085-items', { method: 'POST', body: form }); }
export function paramsWithArgument() { const params = new URLSearchParams('a=1'); params.append('b', '2'); return fetch('/t085-items', { method: 'POST', body: params }); }
export function paramsDeleteTwo() { const params = new URLSearchParams(); params.delete('a', '1'); return fetch('/t085-items', { method: 'POST', body: params }); }
export function formOptionalCall() { const form = new FormData(); form?.append('a', 'b'); return fetch('/t085-items', { method: 'POST', body: form }); }
export function paramsArrowBody() { const params = new URLSearchParams(); ['1'].forEach((v) => params.append('n', v)); return fetch('/t085-items', { method: 'POST', body: params }); }
export function formSpreadArguments() { const form = new FormData(); const pair: [string, string] = ['a', 'b']; form.append(...pair); return fetch('/t085-items', { method: 'POST', body: form }); }
export function formWithGet() { const form = new FormData(); form.append('a', 'b'); return fetch('/t085-items', { method: 'GET', body: form }); }
export function exportedForm() { EXPORTED_FORM.append('a', 'b'); return fetch('/t085-items', { method: 'POST', body: EXPORTED_FORM }); }
export function formInInitObject() { const form = new FormData(); form.append('a', 'b'); const init = { method: 'POST', body: form }; return fetch('/t085-items', init); }
