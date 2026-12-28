import queryString from 'query-string';
import { clean } from 'url-tools';
interface Args { url: string; params?: Record<string, string> }
function target({ url, params }: Args) {
  const rest = url.replace(/^\/|\/$/g, '');
  const address = `/api/v1/${rest}`;
  const full = queryString.stringifyUrl({ url: address, query: params });
  return full;
}
async function request({ url, params }: Args) {
  const address = target({ url, params });
  const method = 'GET';
  return fetch(address, { method });
}
export async function get(args: Args) {
  return (await request(args)).json();
}
export function load(path: string) {
  return fetch('/api/v1' + clean(path));
}
export function idle(name: string) {
  return fetch(clean(name) + '.json');
}
export async function save(url: string, options: { method?: string; body?: string }) {
  return fetch(target({ url }), { ...options, credentials: 'include' });
}
export const version = (base: string) => (path: string) => fetch(base + clean(path));
export const again = (path: string) => (path: string) => fetch(path);
