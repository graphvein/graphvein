// A repository's own command library with commander's method names.
export const program = {
  table: new Map(),
  command(name) {
    const word = name.split("").reverse().join("");
    const entry = { action: (fn) => { this.table.set(word, fn); return entry; } };
    return entry;
  },
  parse() {
    const fn = this.table.get(process.argv[2]);
    if (fn) fn();
  },
};
