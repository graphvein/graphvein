import axios from 'axios';
import { StrictMode } from 'react';
import useSWR, { SWRConfig } from 'swr';
import { Screen } from './Screen';

export function App() {
  useSWR('/api/items');
  return (
    <StrictMode>
      <SWRConfig value={{ revalidateOnFocus: false, fetcher: (url: string) => axios.get(url).then((r) => r.data) }}>
        <Screen id="7" />
      </SWRConfig>
    </StrictMode>
  );
}
