export async function apiFetch(url: string, options: RequestInit = {}) {
  const requestUrl = new URL(url, deployment);
  const apiUrl = new URL(deployment);
  requestUrl.protocol = apiUrl.protocol;
  requestUrl.host = apiUrl.host;
  return fetch(requestUrl.toString(), options);
}
