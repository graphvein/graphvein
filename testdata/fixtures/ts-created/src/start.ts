import { flag } from "./flag";

// The file calls it; the files that import this one do not use it.
if (flag("start")) {
  console.log("started");
}

export const started = 1;
