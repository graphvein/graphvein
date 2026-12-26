import useSWR from 'swr';

const fetcher = (url: string) => fetch(url).then((r) => r.json());
const v2 = (next: any) => (key: any, f: any, config: any) => next(key.replace('/api', '/v2'), f, config);
const options = { use: [v2] };
const slow = { dedupingInterval: 5 };

// Middlewares a constant adds.
export function NamedUse() { return useSWR('/api/items', fetcher, options).data; }
export function SpreadUse() { return useSWR('/api/items', fetcher, { ...options }).data; }
export function NoUse() { return useSWR('/api/items', fetcher, slow).data; }

// A guard inside a text is part of the text.
export function Query({ q }: { q?: string }) { return useSWR('/api/items' + (q && '?q=' + q), fetcher).data; }
export function Member({ item }: { item?: { id: string } }) { return useSWR(`/api/items/${item && item.id}`, fetcher).data; }
export function Whole({ item }: { item?: { id: string } }) { return useSWR(item && `/api/items/${item.id}`, fetcher).data; }
