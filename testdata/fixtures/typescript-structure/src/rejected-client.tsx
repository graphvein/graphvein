// Row TS-F2: tree-sitter rejects this file (a mapped type whose
// key is named `type`), so it claims no
// declaration, import or calls edge; the client-call family still reads it:
// the fetch call's owner is the file node.
import { helper } from "./lib/mixed";
export function load() {
  helper();
  return fetch("/api/rejected");
}
export type View<T> = { [type in keyof T]: string };
