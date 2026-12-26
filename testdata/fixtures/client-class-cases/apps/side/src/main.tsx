import { createRoot } from 'react-dom/client';
import { SWRConfig } from 'swr';
import { Items } from './items';

const Shell = ({ side, children }: any) => (side ? side : children);
createRoot(document.getElementById('root')!).render(
  <Shell side={<Items />}>
    <SWRConfig value={{ fetcher: (url: string) => fetch(url) }}>
      <p>Items</p>
    </SWRConfig>
  </Shell>,
);
