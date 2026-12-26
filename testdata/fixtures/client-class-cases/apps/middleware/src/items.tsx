import useSWR from 'swr';

const fetcher = (url: string) => fetch(url).then((r) => r.json());
export const Items = () => useSWR('/api/items', fetcher).data;
