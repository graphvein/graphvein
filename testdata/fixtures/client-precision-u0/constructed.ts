// Row CP-10 (T094): indirect eval and the Function constructor run code
// in the global scope; in a classic script that reaches top-level bindings.
const F = { method: 'POST' };
export function functionConstructor() {
  new Function("globalThis.x = 1")();
  return fetch('/t081-items', { ...F });
}
export function indirectEval() {
  (0, eval)("globalThis.y = 1");
  return fetch('/t081-items', F);
}
