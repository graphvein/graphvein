// T111 Revision 4 (V-1): a named function or class expression binds its own name inside itself, so a global the rows read by name is not the global there; the file refuses every claim relying on that name.
const streamWithAppend = () => Object.assign(new ReadableStream(), { append() {}, set() {} });
export const formDataExpression = function FormData(this: unknown): unknown {
  if (new.target) return streamWithAppend();
  const form = new FormData(); form.append('k', 'v');
  return fetch('/t085-items', { method: 'POST', body: form });
};
export const paramsExpression = function URLSearchParams(this: unknown): unknown {
  if (new.target) return new ReadableStream();
  const query = new URLSearchParams(); const options = { method: 'PATCH', body: query };
  return fetch('/t085-items', options);
};
const Holder = class FormData {
  constructor() { return new ReadableStream(); }
  static probe() { return fetch('/t085-items', { method: 'POST', body: new FormData() as unknown as BodyInit }); }
};
export function classExpression() { return Holder.probe(); }
export const jsonExpression = function JSON(this: unknown): unknown {
  return fetch('/t085-items', { method: 'PUT', body: JSON.stringify({ a: 1 }) });
};
(jsonExpression as unknown as { stringify: () => unknown }).stringify = () => new ReadableStream();
export const headersExpression = function Headers(this: unknown): unknown {
  if (new.target) return { [Symbol.iterator]: () => { throw new TypeError('not iterable'); } };
  return fetch('/t085-items', { method: 'POST', headers: new Headers() });
};
export const blobExpression = function Blob(this: unknown): unknown {
  if (new.target) return new globalThis.Blob(['inner']);
  const form = new FormData(); form.append('file', new Blob(), 'a.txt');
  return fetch('/t085-items', { method: 'PUT', body: form });
};
