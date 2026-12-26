// An ES module (import syntax): require is not defined; not a site.
import fs from "fs";
const util = require("./util");

export function useUtil() {
  return util.helper(); // TSX-2: no edge
}
