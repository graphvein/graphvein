import axios from 'axios';

const shared = { baseURL: '/api' };
const later = { baseURL: '/v2' };
const named = { ...shared, timeout: 3 };
const replaced = { baseURL: '/api', ...later };
const unknown = { baseURL: '/api', ...(globalThis as { settings?: object }).settings };

// The options an object is created with.
const fromNamed = axios.create(named);
const fromReplaced = axios.create(replaced);
const fromUnknown = axios.create(unknown);
const fromSpread = axios.create({ ...shared });
export const namedItems = () => fromNamed.get('/items');
export const replacedItems = () => fromReplaced.get('/items');
export const unknownItems = () => fromUnknown.get('/items');
export const spreadItems = () => fromSpread.get('/items');

// The options of one call.
const plain = axios.create({ baseURL: '/api' });
const nested = { ...later, timeout: 3 };
export const laterItems = () => plain.get('/items', { baseURL: '/api', ...later });
export const nestedItems = () => plain.get('/items', nested);
export const perhapsItems = (x = true) => plain.get('/items', { ...(x ? later : {}) });
class Handed {
  private inner = axios.create({ baseURL: '/api' });
  get(url: string, config?: object) { return this.inner.get(url, config); }
}
const handed = new Handed();
export const handedItems = () => handed.get('/items', later);
export const headed = () => handed.get('/items', { headers: {} });
export const signalled = (signal?: AbortSignal) => {
  const config = signal ? { signal } : undefined;
  return handed.get('/items', config);
};
export const counted = (signal?: AbortSignal) => {
  const config: { signal?: AbortSignal } = {};
  if (signal) config.signal = signal;
  return handed.get('/items', Object.keys(config).length > 0 ? config : undefined);
};
