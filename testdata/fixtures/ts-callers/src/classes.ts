import { helper, mark, wrap } from "./helpers";

@mark("class") // CW-4: Service -> mark
export class Service {
  value = helper(); // CW-4: Service -> helper
  static shared = helper();
  static {
    helper();
  }
  onSave = () => {
    this.save(); // TSX-28: Service -> Service.save
    this.create(); // TSX-20: create is static
    this.missing?.(); // no member: unresolved
  };
  static onCreate = () => this.create(); // TSX-28: Service -> Service.create
  missing?: () => void;

  @mark("method") // CW-4: Service -> mark
  save(): void {}
  static create(): void {}

  // CW-6: the method -> helper; the function in the default is not read.
  run(count = helper(), later = () => helper()): number {
    return count + later();
  }
}

// NX-4: the constructor of Service runs with `new Heir()`; Error is built in.
export class Heir extends Service {}
export class Refused extends Error {}

export function withDefault(count = helper()): number { // CW-6
  return count;
}

export function inner(): unknown {
  // CW-1: a class inside a function: the function -> helper.
  return class Named {
    value = helper();
  };
}

// CW-U: a class without a name, a namespace and an enum have no record that
// could be the caller; the calls are counted.
export const Anonymous = class {
  value = helper();
};
export namespace Space {
  export const value = helper();
}
enum Level {
  One = helper(),
}
wrap(Level);
