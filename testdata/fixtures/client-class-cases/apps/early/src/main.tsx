import { createRoot } from 'react-dom/client';
import { Items } from './items';
import { Provider } from './provider';

createRoot(document.getElementById('root')!).render(
  <Provider off>
    <Items />
  </Provider>,
);
