// ADR 0152: a tagged template with type arguments is a call of its tag. The
// short form `sql<Row>` before a template parsed as two comparisons before,
// without an error.
export interface Row { id: string }
export function sql<T>(parts: TemplateStringsArray, ...values: unknown[]): T[] { return []; }
export function id() { return "a"; }
export const long = () => sql<{ id: string }>`select ${id()}`;
export const short = () => sql<Row>`select ${id()}`;
export async function awaited() { return await sql<Row>`select 1`; }
export function* yielded() { yield* sql<Row>`select 1`; id(); }
export function next() {
  return sql<Row>
    `select 2`;
}
// A generic call after an operator is the operand, not a call of `!id`.
export function pick<T>(value: T) { return value; }
export function negated() { return !pick<string>(id()); }
export function joined(n: number) { return n + pick<number>(1); }
// Comparisons stay comparisons: pick is called once, by the last one.
export function compared(a: number, b: number, c: number) {
  return a < b && c > (a) || a < b || c > pick(b);
}
// A tagged template takes any escape.
export const path = () => String.raw`C:\users\x`;
export function afterRaw() { return id(); }
