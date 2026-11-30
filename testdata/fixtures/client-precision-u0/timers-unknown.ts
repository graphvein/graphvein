// Row CP-10 (T094): a timer argument not proven a function (a parameter).
const TU = { method: 'POST' };
export function timerParameter(handler: string) {
  setTimeout(handler, 0);
  return fetch('/t081-items', { ...TU });
}
