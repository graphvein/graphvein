// Rows FI-17 refused: the Blob name is bound in the file (a local class, not a Blob: the mutator throws).
class Blob { constructor(_parts: unknown[]) {} }
export function shadowedBlob() { const form = new FormData(); form.append('file', new Blob(['x']) as unknown as globalThis.Blob, 'a.txt'); return fetch('/t085-items', { method: 'POST', body: form }); }
