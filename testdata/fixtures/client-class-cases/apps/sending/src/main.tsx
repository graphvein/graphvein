import { createRoot } from 'react-dom/client';
import { SWRConfig } from 'swr';
import { Items } from './items';
import { send } from './send';

createRoot(document.getElementById('root')!).render(
  <SWRConfig value={{ fetcher: (url: string) => send(url) }}>
    <Items />
  </SWRConfig>,
);
