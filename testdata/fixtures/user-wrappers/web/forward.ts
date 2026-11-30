import { fetchData } from './api';
// A function forwarding to a declared wrapper is no wrapper by the
// declaration (row UD-L2): this call is dynamic, and get's callers give
// no client call.
export function get(url: string) {
  return fetchData(url);
}
export const viaForward = () => get('/t088-ud/items');
