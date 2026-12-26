import { createRoot } from 'react-dom/client';
import { SWRConfig } from 'swr';
import { Items } from './items';

const v2 = (next: any) => (key: any, f: any, config: any) => next(key.replace('/api', '/v2'), f, config);
createRoot(document.getElementById('root')!).render(
  <SWRConfig value={{ use: [v2] }}>
    <Items />
  </SWRConfig>,
);
