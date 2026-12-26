import { createRoot } from 'react-dom/client';
import { SWRConfig } from 'swr';
import { Items } from './items';

createRoot(document.getElementById('root')!).render(
  <SWRConfig value={{ refreshInterval: 3000, fetcher: (resource, init) => fetch(resource, init).then((res) => res.json()) }}>
    <Items />
  </SWRConfig>,
);
