// Row FI-2: init identifiers of a function or block scope.
export async function owncastShape() {
  const options = { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ a: 1 }) };
  const response = await fetch('/t085-items', options);
  return response;
}
export function blockScoped(flag = true) {
  if (flag) {
    const o = { method: 'DELETE' };
    return fetch('/t085-items', o);
  }
  return null;
}
export function enclosing() {
  const o = { method: 'PATCH' };
  return [1].map(() => fetch('/t085-items', o));
}
const TOP = { method: 'POST' };
export function shadowedByConst() { const TOP = { method: 'PUT' }; return fetch('/t085-items', TOP); }
export function shadowedByParam(TOP: RequestInit) { return fetch('/t085-items', TOP); }
export function shadowedByLet() { let TOP = { method: 'PUT' }; return fetch('/t085-items', TOP); }
export function declaredAfter() { const r = fetch('/t085-items', o); const o = { method: 'PUT' }; return r; }
export function sibling(flag: boolean) { if (flag) { const s = { method: 'PUT' }; console.log(s.method); } return fetch('/t085-items', s); }
// Row CP-7 (T093): a pattern name shadows the module's init const TOP.
export function shadowedByPattern({ TOP }: { TOP: RequestInit }) { return fetch('/t085-items', TOP); }
export const shadowedByArrowPattern = ({ TOP }: { TOP: RequestInit }) => fetch('/t085-items', TOP);
export function shadowedByRenamed({ a: TOP }: { a: RequestInit }) { return fetch('/t085-items', TOP); }
export function shadowedByRest(...TOP: RequestInit[]) { return fetch('/t085-items', TOP[0]); }
export function shadowedByArray([TOP]: RequestInit[]) { return fetch('/t085-items', TOP); }
export function shadowedByForOf(xs: { TOP: RequestInit }[]) { for (const { TOP } of xs) { return fetch('/t085-items', TOP); } return null; }
export function shadowedByCatch() { try { throw {}; } catch ({ TOP }) { return fetch('/t085-items', TOP); } }
