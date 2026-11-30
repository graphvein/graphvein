// Row CP-10 (T094): a Promise executor's resolve parameter written with a
// string is no proven function.
const TW = { method: 'POST' };
export async function timerWrittenResolve() {
  await new Promise<void>((resolve) => { resolve = 'globalThis.w = 1' as never; setTimeout(resolve, 0); });
  return fetch('/t081-items', { ...TW });
}
