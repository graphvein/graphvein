// T111 Revision 4 (V-2): an object or array literal body is proven no stream and convertible only when its entries are plain data properties (no method, accessor, computed or numeric key, spread, `__proto__`, `toString` or `valueOf` key) and its array elements primitive forms or such literals.
const PLAIN = { a: 1, 'b-c': 'x' };
const STREAMING = { async *[Symbol.asyncIterator]() { yield new Uint8Array(1); } };
const THROWING = { toString() { throw new Error('x'); } };
export function plainObject() { return fetch('/t085-items', { method: 'PUT', body: { a: 1, 'b-c': [2] } as unknown as BodyInit }); }
export function plainConst() { return fetch('/t085-items', { method: 'POST', body: PLAIN as unknown as BodyInit }); }
export function plainArray() { return fetch('/t085-items', { method: 'PATCH', body: [1, 'a', null, { a: 1 }, [2, `t${3}`]] as unknown as BodyInit }); }
export function methodToString() { return fetch('/t085-items', { method: 'POST', body: { toString() { throw new Error('x'); } } as unknown as BodyInit }); }
export function asyncIterator() { return fetch('/t085-items', { method: 'POST', body: { async *[Symbol.asyncIterator]() { yield new Uint8Array(1); } } as unknown as BodyInit }); }
export function asyncIteratorConst() { return fetch('/t085-items', { method: 'POST', body: STREAMING as unknown as BodyInit }); }
export function protoEntry() { return fetch('/t085-items', { method: 'POST', body: { __proto__: ReadableStream.prototype } as unknown as BodyInit }); }
export function toStringData() { return fetch('/t085-items', { method: 'PUT', body: { toString: () => { throw new Error('x'); } } as unknown as BodyInit }); }
export function toStringString() { return fetch('/t085-items', { method: 'PUT', body: { 'toString': 5 } as unknown as BodyInit }); }
export function spreadEntry() { return fetch('/t085-items', { method: 'POST', body: { ...THROWING } as unknown as BodyInit }); }
export function getterEntry() { return fetch('/t085-items', { method: 'POST', body: { get a() { return 1; } } as unknown as BodyInit }); }
export function arrayThrowing() { return fetch('/t085-items', { method: 'POST', body: [THROWING] as unknown as BodyInit }); }
export function arrayNestedMethod() { return fetch('/t085-items', { method: 'POST', body: [[{ toString() { throw new Error('y'); } }]] as unknown as BodyInit }); }
export function arraySymbol() { return fetch('/t085-items', { method: 'POST', body: [Symbol('s')] as unknown as BodyInit }); }
