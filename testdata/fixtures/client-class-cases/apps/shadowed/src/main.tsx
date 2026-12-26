import { createRoot } from 'react-dom/client';
import { SWRConfig } from 'swr';
import { fetcher } from './fetcher';
import { Items } from './items';

function App() {
  const fetcher = (url: string) => fetch('/v2' + url).then((r) => r.json());
  return (
    <SWRConfig value={{ fetcher }}>
      <Items />
    </SWRConfig>
  );
}
void fetcher;
createRoot(document.getElementById('root')!).render(<App />);
