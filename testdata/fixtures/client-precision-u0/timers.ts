// Row CP-10 (T094): a timer given a code string (or any first argument
// not proven a function) runs global code, as indirect eval.
const TM = { method: 'POST' };
export function timerString() {
  setTimeout("globalThis.tm = 1", 0);
  return fetch('/t081-items', { ...TM });
}
