// fetchData forwards its first argument to fetch with a request built from
// its options; the `??=` write is outside rows DO-2 to DO-4, so no rule
// proves it a wrapper: it is the client-wrapper question of this fixture.
interface FetchOptions {
  data?: unknown;
  method?: string;
  auth?: boolean;
}

export async function fetchData(url: string, options?: FetchOptions) {
  const { data, method = 'GET', auth = true } = options || {};
  const requestOptions: RequestInit = { method };
  if (data) {
    requestOptions.body = JSON.stringify(data);
  }
  if (auth) {
    requestOptions.credentials ??= 'include';
  }
  const response = await fetch(url, requestOptions);
  return response.json();
}
