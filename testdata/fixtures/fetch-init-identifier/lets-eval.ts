// Row FI-15 refusals (T111): a direct eval in the block may write the `let`.
export function letEval() {
  let body: BodyInit = 'x';
  eval('body = new ReadableStream()');
  return fetch('/t085-items', { method: 'PUT', body });
}
