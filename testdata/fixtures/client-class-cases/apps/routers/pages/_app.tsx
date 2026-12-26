import { SWRConfig } from 'swr';

export default function App({ Component, pageProps }: any) {
  return (
    <SWRConfig value={{ fetcher: (url: string) => fetch(url).then((r) => r.json()) }}>
      <Component {...pageProps} />
    </SWRConfig>
  );
}
