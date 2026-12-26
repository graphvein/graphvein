import axios from 'axios';
import useSWR from 'swr';
import { fetcher, merge, send } from './fetcher';
import { http } from './methods';

const KEYS = { items: '/api/items' };
const itemKey = (id: string) => `/api/items/${id}`;
const local = async (url: string) => {
  const res = await fetch(url);
  return res.json();
};

export function Constant() { return useSWR(KEYS.items, fetcher).data; }
export function Builder({ id }: { id: string }) { return useSWR(itemKey(id), fetcher).data; }
export function Guarded({ id }: { id?: string }) { return useSWR(id && `/api/items/${id}`, fetcher<object>).data; }
export function Conditional({ id }: { id?: string }) {
  const key = id ? `/api/items/${id}` : undefined;
  return useSWR(key, local).data;
}
export function Merged() { return useSWR('/api/items', merge).data; }
export function Inside() {
  const own = (url: string) => axios.get(url).then((r) => r.data);
  return useSWR('/api/items', own).data;
}
export function Block() {
  return useSWR('/api/items', async (url: string) => {
    const res = await axios.get(url);
    return res.data;
  }).data;
}
export function Through() { return useSWR('/items', (url: string) => http.get(url)).data; }
export function Member() { return useSWR('/items', http.instance.get).data; }
export function Closed() { return useSWR('items', () => fetch('/api/items')).data; }
export function Provided() { return useSWR('/v2/items').data; }
export function ProvidedMaybe({ id }: { id?: string }) { return useSWR(id ? itemKey(id) : null).data; }

// Not read.
export function List({ id }: { id: string }) { return useSWR(['/api/items', id], ([url]: string[]) => fetcher(url)).data; }
export function Posted() { return useSWR('/api/items', send).data; }
export function Changed() {
  return useSWR('/api/items', (url: string) => {
    url = url.replace('/api', '/v2');
    return fetch(url);
  }).data;
}
export function Twice() {
  return useSWR('/api/items', (url: string) => fetch(url).then(() => fetch('/v2/items'))).data;
}
export function Unknown({ url }: { url: string }) { return useSWR(url, fetcher).data; }
export function Middled() {
  return useSWR('/api/items', fetcher, { use: [(next: any) => (key: string, ...rest: any[]) => next(key.replace('/api', '/v2'), ...rest)] }).data;
}
export function OwnMiddled(options: object) { return useSWR('/api/items', { ...options }).data; }
export function Configured() { return useSWR('/api/items', { fetcher: send, revalidateOnFocus: false }).data; }
export function ConfiguredGet() { return useSWR('/api/items', { fetcher: local, revalidateOnFocus: false }).data; }
export function ClosedByName() {
  const load = () => fetch('/api/items');
  return useSWR('item list', load).data;
}
