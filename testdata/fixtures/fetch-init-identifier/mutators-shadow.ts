// Row FI-17 refused: the FormData name is bound in the file (a local class that reads as a stream).
class FormData { append(_n: string, _v: string) {} async *[Symbol.asyncIterator]() { yield new Uint8Array(1); } }
export function shadowedForm() { const form = new FormData(); form.append('a', 'b'); return fetch('/t085-items', { method: 'POST', body: form as unknown as BodyInit }); }
