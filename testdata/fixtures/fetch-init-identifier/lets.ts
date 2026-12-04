// Row FI-15 (T111): a block `let` with one declarator that nothing in its block writes.
let TOP_BODY: BodyInit = 'x';
export function letBody(x: object) {
  let body = JSON.stringify(x);
  return fetch('/t085-items', { method: 'PUT', body });
}
export function letHeaders() {
  let headers = { 'Content-Type': 'application/json' };
  return fetch('/t085-items', { method: 'POST', headers });
}
export function letWrittenLater(s: ReadableStream) {
  let body: BodyInit = 'x';
  const sent = fetch('/t085-items', { method: 'PUT', body });
  body = s;
  return sent;
}
export function letWrittenInClosure() {
  let body: BodyInit = 'x';
  const swap = () => { body = new ReadableStream(); };
  swap();
  return fetch('/t085-items', { method: 'PUT', body });
}
export function letWrittenInBlock(flag = true) {
  let body: BodyInit = 'x';
  if (flag) { body = new ReadableStream(); }
  return fetch('/t085-items', { method: 'PUT', body });
}
export function letHoistedWrite() {
  let body: BodyInit = 'x';
  swap();
  return fetch('/t085-items', { method: 'PUT', body });
  function swap() { body = new ReadableStream(); }
}
export function letTwoDeclarators() {
  let body: BodyInit = 'x', other = 1;
  return fetch('/t085-items', { method: 'PUT', body: other ? body : body });
}
export function letTopLevel() { return fetch('/t085-items', { method: 'PUT', body: TOP_BODY }); }
