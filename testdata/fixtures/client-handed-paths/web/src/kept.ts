import { create } from 'axios';
import { send } from './request';

type Options = { path: string; method?: string; init?: { method?: string } };

// HP-U: another name of the object, or of an entry, is written.
const aliased = async (o: Options) => { const c = o; c.method = 'PUT'; return fetch(`/api${o.path}`, o); };
const aliasedPath = async (o: Options) => { const c = o; c.path = '/orders'; return fetch(`/api${o.path}`, { method: 'POST' }); };
const entry = async (o: Options) => { const { init } = o; init!.method = 'PUT'; return fetch(`/api${o.path}`, { method: o.init!.method }); };
const inside = async (o: Options) => { const self = { o }; self.o.method = 'PUT'; return fetch(`/api${o.path}`, o); };
const listed = async (o: Options) => { [o].forEach((x) => { x.method = 'PUT'; }); return fetch(`/api${o.path}`, o); };
const same = <T>(x: T) => x;
const given = async (o: Options) => { const w = same(o); w.method = 'PUT'; return fetch(`/api${o.path}`, o); };
const tune = ({ init }: Options) => { init!.method = 'PUT'; };
const nested = async (o: Options) => fetch(`/api${o.path}`, { method: o.init!.method });

// HP-1: uses that write nothing.
const show = (o: Options) => { console.log(o.path); };
const looked = async (o: Options) => {
  show(o);
  const copy = { ...o };
  copy.method = 'GET';
  const { method } = o;
  return fetch(`/api${o.path}`, { method, body: JSON.stringify(Object.keys(o)) });
};

// HP-1: a rest of a constant pattern, a renamed name, and a second parameter
// that is a segment behind the path.
const rest = async (options: { path: string; headers?: object; method?: string }) => {
  const { path: at, headers, ...more } = options;
  return fetch(`/api${at}`, { ...more, headers: { ...headers } });
};
const below = async ({ path, id }: { path: string; id?: string }) => {
  const at = id ? `/api${path}/${id}` : `/api${path}`;
  return fetch(at, { method: id ? 'DELETE' : 'GET' });
};

// HP-1: behind a base that ends with a slash.
const ROOT = '/api/';
const under = async (o: { path: string }) => fetch(ROOT + o.path);
const item = async (o: { id: string }) => fetch(`/api/items/${o.id}`);

// HP-6: a decided condition with `!`, and on a name kept in between.
const plain = async (path: string, { raw }: { raw?: boolean } = {}) => {
  const at = !raw ? `/api${path}` : path;
  return fetch(at);
};
const between = async (o: { path: string }) => {
  const n = { ...o };
  const { path } = n;
  const at = path.startsWith('/v2') ? path : `/api${path}`;
  return fetch(at);
};

// HP-1: an empty alternative of the path is no request.
const chosen = async (o: { url: string }) => (o.url ? fetch(o.url) : undefined);

class Loader {
  load(o: { url: string }) { return fetch(o.url); }
  go() { return this.load({ url: '/items' }); }
}
// HP-U: the method another class replaces.
class ApiLoader extends Loader {
  load(o: { url: string }) { return fetch(`/api${o.url}`); }
}

// `create` by name is axios.create (row KC-6).
const v2 = create({ baseURL: '/v2' });

export const kept: Record<string, (x?: boolean) => unknown> = {
  aliased: () => aliased({ path: '/items', method: 'POST' }),
  aliasedPath: () => aliasedPath({ path: '/items' }),
  entry: () => entry({ path: '/items', init: { method: 'POST' } }),
  inside: () => inside({ path: '/items', method: 'POST' }),
  listed: () => listed({ path: '/items', method: 'POST' }),
  given: () => given({ path: '/items', method: 'POST' }),
  tuned: () => {
    const c = { path: '/items', init: { method: 'POST' } };
    tune(c);
    return nested(c);
  },
  callers: () => {
    const o: Options = { path: '/items', method: 'POST' };
    const p = o;
    p.method = 'PUT';
    return send(o);
  },
  untouched: () => nested({ path: '/items', init: { method: 'POST' } }),
  looked: () => looked({ path: '/orders', method: 'POST' }),
  rested: () => rest({ path: '/orders' }),
  restedPost: () => rest({ path: '/orders', method: 'POST' }),
  belowOne: () => below({ path: '/items', id: 'a7' }),
  belowAll: () => below({ path: '/items' }),
  under: () => under({ path: 'admin/config/name' }),
  item: () => item({ id: 'a7' }),
  prefixedPlain: () => plain('/items'),
  raw: () => plain('/items', { raw: true }),
  betweenApi: () => between({ path: '/orders' }),
  betweenV2: () => between({ path: '/v2/items' }),
  chosen: (x = true) => chosen({ url: x ? '/api/orders' : '' }),
  replacedMethod: () => new ApiLoader().go(),
  named: () => v2.get('/items'),
};
