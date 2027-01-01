import { OldStyle } from "./models";

export function legacy() {
  return new OldStyle(); // NX-2: a function used as a constructor
}
