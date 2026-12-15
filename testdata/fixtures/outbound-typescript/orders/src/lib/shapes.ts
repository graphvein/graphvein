// Reached only through `import type` (erased by the compiler): not
// server-side, the client call rows apply.
export interface Shape {
  name: string;
}

export async function probe() {
  return fetch('/users');
}
