// Row FI-15 refusals (T111): a with statement in the block may write the `let` (sloppy script).
export function letWith(scope) {
  let body = 'x';
  with (scope) { body = new ReadableStream(); }
  return fetch('/t085-items', { method: 'PUT', body });
}
