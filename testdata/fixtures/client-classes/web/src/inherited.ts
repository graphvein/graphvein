// A fetch client whose subclass holds the addresses.
class Service {
  protected server: string;
  constructor(server: string) { this.server = server; }
  private send(method: string, path: string, data?: unknown) {
    return fetch(`${this.server}${path}`, { method, body: data !== undefined ? JSON.stringify(data) : undefined });
  }
  read(path: string) { return this.send('GET', path); }
  save(path: string, data: unknown) { return this.send('POST', path, data); }
  drop(path: string) { return this.send('DELETE', path); }
  open(path: string) { return this.send('GET', path); }
}
export class ItemService extends Service {
  list() { return this.read('/items'); }
  one(id: string) { return this.read(`/items/${id}`); }
  remove(id: string) { return this.drop(`/items/${id}`); }
  add() { return this.save('/items', {}); }
  parent() { return super.read('/items'); }
  opened() { return this.open('/items'); }
}
export class LoggedService extends ItemService {
  open(path: string) { return this.read(path.replace('/items', '/v2/items')); }
}
export const service = new ItemService('/api');
export const logged = new LoggedService('/api');

// The address is a setting of the page.
class Remote {
  constructor(private readonly root: string) {}
  get(path: string) { return fetch(`${this.root}${path}`); }
}
export const remote = new Remote(import.meta.env.VITE_ITEMS_URL);
export const settings = () => remote.get('/api/items');

// A class handed to code that constructs it.
export class Loose {
  constructor(private readonly root: string) {}
  get(path: string) { return fetch(`${this.root}${path}`); }
}
const make = (K: typeof Loose) => new K('/v2');
export const loose = new Loose('/api');
export const other = make(Loose);
export const loosely = () => loose.get('/items');
