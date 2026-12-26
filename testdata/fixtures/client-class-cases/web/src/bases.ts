import axios from 'axios';

// The base address of a client, from the constructor's parameter.
class Several {
  private several;
  constructor(baseURL: string) { this.several = axios.create({ baseURL }); }
  get(path: string) { return this.several.get(path); }
}
const one = new Several('/v2');
export const another = new Several('/api');
export const severalItems = () => one.get('/items');

class Single {
  private single;
  constructor(root?: string) { this.single = axios.create({ baseURL: root || '/api' }); }
  get(path: string) { return this.single.get(path); }
}
const single = new Single('/v2');
export const singleItems = () => single.get('/items');

class Checked {
  private checked;
  constructor(root?: string) { this.checked = axios.create({ baseURL: root && root.length ? root : '/api' }); }
  get(path: string) { return this.checked.get(path); }
}
const checked = new Checked('/v2');
export const checkedItems = () => checked.get('/items');

class Measured {
  constructor(private readonly root?: string) {}
  get(path: string) {
    return fetch(`${this.root}${path}`);
  }
}
class Outer {
  private inner;
  constructor(root: string) { this.inner = new Measured(root && root.length ? root : '/api'); }
  list() { return this.inner.get('/items'); }
}
const outer = new Outer('/v2');
export const outerItems = () => outer.list();

class Optioned {
  private optioned;
  constructor(root: string) {
    const settings = { baseURL: root, timeout: 5 };
    this.optioned = axios.create({ ...settings });
  }
  get(path: string) { return this.optioned.get(path); }
}
const optioned = new Optioned('/v2');
export const optionedToo = new Optioned('/api');
export const optionedItems = () => optioned.get('/items');
