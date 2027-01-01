// ADR 0152: type syntax that made the whole file unread before.
import { id } from "./typed-templates";
export async function mocked(original: <T>() => Promise<T>) {
  return await original<typeof import("./typed-templates")>();
}
export type Rows = import("./typed-templates").Row[];
export type Named = import("./typed-templates").Row["id"];
export class Box<out T> { constructor(readonly value: T) {} }
export interface Store<in K, in out V extends object> { key(k: K): V }
export type Plain<out> = out;
export type Listener = (string) => void;
export type Guess = (unknown) => void;
export interface Matcher {
  in: string
  instanceof(kind: unknown): boolean
  <T extends string>(value: T): T
}
export type Escaped = `a \`quoted\` ${string}`;
export function afterForms() { return id(); }
