// Row CP-10 (T094): timers given functions run no code strings.
const TS = { method: 'POST' };
function tick() {}
const tock = () => {};
export function timerFunctions() {
  setTimeout(() => {}, 0);
  setInterval(tick, 1000);
  setTimeout(tock, 0);
  return fetch('/t081-items', { ...TS });
}
export async function timerResolve() {
  await new Promise((resolve) => setTimeout(resolve, 0));
  return fetch('/t081-items', { ...TS });
}
