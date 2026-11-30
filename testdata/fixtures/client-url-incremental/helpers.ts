// Rows QM-2 and QM-D: query-suffix helpers.
import buildQueryStringUrl from './create-query-param-string';

const addQueryParams = (url: string, params: Record<string, unknown>): string => {
  return buildQueryStringUrl(url, params);
};
const logged = (url: string, params: Record<string, unknown>): string => {
  console.log(params);
  return buildQueryStringUrl(url, params);
};
function trimmed(p: string) {
  return p.trim();
}
function viaArguments(p: string) {
  console.log(p);
  arguments[0] = '/t087/users';
  return p;
}
function written(p: string) {
  console.log(p);
  p = '/t087/users';
  return `${p}?a`;
}
function extended(p: string) {
  console.log(p);
  return p + '/x';
}
function shadowed(p: string) {
  console.log(p);
  if (p) {
    const p = '/t087/users';
    return p;
  }
  return p;
}
function fallsThrough(p: string) {
  console.log(p);
  if (p) {
    return `${p}?a`;
  }
}
function plusQuery(p: string, page: number) {
  console.log(page);
  return p + '?page=' + page;
}
export function flows() {
  const url = addQueryParams(`/t087/flows`, { page: 1 });
  return fetch(url);
}
export function flowsDirect() {
  return fetch(addQueryParams(`/t087/flows`, { components_only: true }));
}
export function folder(params = { id: 'p1', page: 3 }) {
  params.page = 1;
  const url = addQueryParams(`/t087/projects/${params.id}`, params);
  return fetch(url);
}
export function chained() {
  return fetch(logged('/t087/flows', { a: 1 }));
}
export function direct() {
  return fetch(buildQueryStringUrl('/t087/items', {}));
}
export function suffixPlus() {
  return fetch(plusQuery('/t087/items', 2));
}
export function useTrimmed() {
  return fetch(trimmed(' /t087/items'));
}
export function useArguments() {
  return fetch(viaArguments('/t087/items'));
}
export function useWritten() {
  return fetch(written('/t087/items'));
}
export function useExtended() {
  return fetch(extended('/t087/items'));
}
export function useShadowed() {
  return fetch(shadowed('/t087/items'));
}
export function useFallsThrough() {
  return fetch(fallsThrough('/t087/items'));
}
