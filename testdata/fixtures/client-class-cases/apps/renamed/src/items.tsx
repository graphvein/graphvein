import { Provider, useSWR } from './swr';

export const Items = () => (
  <Provider value={{ fetcher: (url: string) => fetch('/v2' + url).then((r) => r.json()) }}>
    <List />
  </Provider>
);
const List = () => useSWR('/items').data;
