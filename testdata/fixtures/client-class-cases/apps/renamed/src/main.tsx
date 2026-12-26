import { createRoot } from 'react-dom/client';
import { SWRConfig } from 'swr';
import { Items } from './items';

createRoot(document.getElementById('root')!).render(
  <SWRConfig value={{ fetcher: (url: string) => fetch(url).then((r) => r.json()) }}>
    <Items />
  </SWRConfig>,
);
