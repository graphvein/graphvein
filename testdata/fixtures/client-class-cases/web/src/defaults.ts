// A known argument in front of a default.
class Or {
  private root: string;
  constructor(root?: string) { this.root = root || '/api'; }
  get(path: string) { return fetch(`${this.root}${path}`); }
}
class Nullish {
  private root: string;
  constructor(root?: string) { this.root = root ?? '/api'; }
  get(path: string) { return fetch(`${this.root}${path}`); }
}
const or = new Or('/v2');
const nullish = new Nullish('/v2');
export const orItems = () => or.get('/items');
export const nullishItems = () => nullish.get('/items');

// The same with the slash at the end taken off, and two objects.
class Stripped {
  private root: string;
  constructor(root: string) { this.root = root.replace(/\/$/, ''); }
  get(path: string) { return fetch(`${this.root}${path}`); }
}
class Two {
  private root: string;
  constructor(root: string) { this.root = root.replace(/\/$/, ''); }
  get(path: string) { return fetch(`${this.root}${path}`); }
}
const stripped = new Stripped('/v2/');
const first = new Two('/v2');
const second = new Two('/api');
export const strippedItems = () => stripped.get('/items');
export const firstItems = () => first.get('/items');
export const others = [second];
