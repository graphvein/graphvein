// T088 user-declared wrapper fixture: functions the source does not prove
// HTTP client wrappers; graphvein.yaml declares some of them.
// fetchData builds its init in a local object it writes, so the method
// is not provable (owncast's form). Declared: url 0, options method.
export async function fetchData(url: string, options?: { method?: string; data?: unknown }) {
  const init: RequestInit = {};
  init.method = options?.method ?? 'GET';
  const response = await fetch(url, init);
  return response.json();
}
// request(method, url): declared url 1, method argument 0, default GET.
export function request(method: string, url: string) {
  const init: RequestInit = {};
  init.method = method;
  return fetch(url, init);
}
// postForm({url, body}): declared url {argument 0, property url}, POST.
export function postForm(opts: { url: string; body: unknown }) {
  const init: RequestInit = {};
  init.method = 'POST';
  return fetch(opts.url, init);
}
// listen(url): declared with method unknown.
export function listen(url: string) {
  return new EventSource(url);
}
// retrying writes its URL parameter: declared, refused (row UD-R2).
export function retrying(url: string) {
  url = url.trim();
  return fetch(url, { method: 'GET' });
}
// shaped takes a destructuring pattern: declared, refused (row UD-R2).
export function shaped({ url }: { url: string }) {
  return fetch(url);
}
// proven is a wrapper the source proves: declared, not used (row UD-R3).
export function proven(path: string) {
  return fetch(`/t088-ud${path}`);
}
// notExported is not exported: declared, not found (row UD-R1).
function notExported(url: string) {
  const init: RequestInit = {};
  return fetch(url, init);
}
export const size = 3;
