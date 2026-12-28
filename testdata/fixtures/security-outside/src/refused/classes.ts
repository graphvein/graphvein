import { RemoteSource } from "remote-source";
import { ChangedParameter, NeverSends, NoClient, WrittenAgain } from "./bases";

export class A extends ChangedParameter {
  constructor() {
    super("https://a.planted-refused.com");
  }
}

export class B extends WrittenAgain {
  constructor() {
    super("https://b.planted-refused.com");
  }
}

export class C extends NeverSends {
  constructor() {
    super("https://c.planted-refused.com");
  }
}

export class D extends NoClient {
  constructor() {
    super("https://d.planted-refused.com");
  }
}

// The base class belongs to a package.
export class E extends RemoteSource {
  constructor() {
    super("https://e.planted-refused.com");
  }
}

// No request: the text of an error is no address that is called.
export class F extends Error {
  constructor() {
    super("https://f.planted-refused.com");
  }
}
