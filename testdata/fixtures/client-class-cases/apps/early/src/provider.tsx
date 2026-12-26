import { SWRConfig } from 'swr';

export function Provider({ children, off }: any) {
  if (off) return children;
  return <SWRConfig value={{ fetcher: (url: string) => fetch(url) }}>{children}</SWRConfig>;
}
