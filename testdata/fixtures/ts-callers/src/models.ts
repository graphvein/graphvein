export class Mailer {
  constructor(readonly name: string) {}
}

export class Plain {}

// An interface and a class of one name are one value: `new` reads the class.
export class Merged {}
export interface Merged {
  extra?: string;
}

export function OldStyle(this: { made: boolean }): void {
  this.made = true;
}

export const notAClass = { Mailer };
