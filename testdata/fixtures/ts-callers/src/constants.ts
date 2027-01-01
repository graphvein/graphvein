import { helper, wrap } from "./helpers";

// CW-3: exported constant -> helper, wrap.
export const top = helper();
export const built = wrap(() => {
  helper();
});
export const table = { arrow: () => helper(), named() { helper(); } }; // the method `named` is its own caller (CW-1)

// CW-5: no record stands for these; the file -> helper, wrap.
const local = wrap(() => helper());
export const { a } = { a: helper() };
[1, 2].forEach(() => {
  helper();
});
if (local) helper();
export default wrap(helper());
