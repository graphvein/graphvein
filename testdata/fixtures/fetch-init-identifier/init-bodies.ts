// Rows FI-17 and FI-18: FormData bodies with Blob and File three-argument mutators, and bodies read through an init object (T111 Part B Revision 3).
function keep(_v: unknown) {}
const MODULE_UPLOAD = new FormData();
MODULE_UPLOAD.append('file', new Blob(['module']), 'module.txt');
const MODULE_OPTIONS = { method: 'POST', body: MODULE_UPLOAD };
const EXPORTED_UPLOAD = new FormData();
export const EXPORTED_OPTIONS = { method: 'POST', body: EXPORTED_UPLOAD };
export function blobAppend() { const form = new FormData(); form.append('file', new Blob(['x']), 'a.txt'); return fetch('/t085-items', { method: 'POST', body: form }); }
export function fileSet() { const form = new FormData(); form.set('file', new File([new Uint8Array([1, 2])], 'f.bin', { type: 'application/octet-stream' }), 42); return fetch('/t085-items', { method: 'PUT', body: form }); }
export function blobUndefinedName(part: ArrayBuffer) { const form = new FormData(); form.append('a', 'b'); form.append('file', new Blob([part], { type: 'text/plain' }), undefined); form.delete('a'); return fetch('/t085-items', { method: 'PATCH', body: form }); }
export function initObject() { const form = new FormData(); form.append('a', 'b'); const options = { method: 'POST', body: form }; return fetch('/t085-items', options); }
export function initObjectShorthand() { const body = new URLSearchParams(); body.set('q', '1'); const init = { method: 'PUT', body }; return fetch('/t085-items', init); }
export function uploadExample(buffer: Uint8Array, name: string) { const formData = new FormData(); formData.append('file', new Blob([buffer]), name); const options = { method: 'POST', headers: { 'x-api-key': 'key' }, body: formData }; return fetch('/t085-items', options); }
export function initObjectUnfilled() { const form = new FormData(); const options = { method: 'DELETE', body: form }; return fetch('/t085-items', options); }
export function letInitObject() { let form = new FormData(); form.append('f', new File(['x'], 'x.txt'), 'x.txt'); const options = { method: 'PATCH', body: form } as RequestInit; return fetch('/t085-items', options); }
export function moduleInitObject() { return fetch('/t085-items', MODULE_OPTIONS); }
export function blobVariable() { const blob = new Blob(['x']); const form = new FormData(); form.append('file', blob, 'a.txt'); return fetch('/t085-items', { method: 'POST', body: form }); }
export function blobSpread() { const parts: [BlobPart[]] = [['x']]; const form = new FormData(); form.append('file', new Blob(...parts), 'a.txt'); return fetch('/t085-items', { method: 'POST', body: form }); }
export function paramsBlob() { const params = new URLSearchParams(); params.append('file', new Blob(['x']), 'a.txt'); return fetch('/t085-items', { method: 'POST', body: params }); }
export function stringThreeArguments() { const form = new FormData(); form.set('file', 'text', 'a.txt'); return fetch('/t085-items', { method: 'POST', body: form }); }
export function exportedInitObject() { EXPORTED_UPLOAD.append('a', 'b'); return fetch('/t085-items', EXPORTED_OPTIONS); }
export function writtenInitObject() { const form = new FormData(); const options: RequestInit = { method: 'POST', body: form }; options.method = 'GET'; return fetch('/t085-items', options); }
export function passedInitObject() { const form = new FormData(); const options = { method: 'POST', body: form }; keep(options); return fetch('/t085-items', options); }
export function readInitObject() { const form = new FormData(); const options = { method: 'POST', body: form }; const body = options.body; Object.setPrototypeOf(body, { async *[Symbol.asyncIterator]() { yield new Uint8Array(1); } }); return fetch('/t085-items', options); }
export function spreadInitObject() { const form = new FormData(); const options = { method: 'POST', body: form }; return fetch('/t085-items', { ...options }); }
export function letHolder() { const form = new FormData(); let options = { method: 'POST', body: form }; return fetch('/t085-items', options); }
export function escapedHeldBody() { const form = new FormData(); keep(form); const options = { method: 'POST', body: form }; return fetch('/t085-items', options); }
export function nestedHolder() { const form = new FormData(); const wrapper = { init: { method: 'POST', body: form } }; return fetch('/t085-items', wrapper.init); }
export function otherKeyHolder() { const form = new FormData(); const options = { method: 'POST', body: 'x', headers: form }; return fetch('/t085-items', options); }
export function getInitObject() { const form = new FormData(); form.append('file', new Blob(['x']), 'a.txt'); const options = { method: 'GET', body: form }; return fetch('/t085-items', options); }
