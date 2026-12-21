// Rows DO-1 to DO-4: the owncast fetchData shape.
const ADMIN_USERNAME = process.env.T125_ADMIN_USERNAME;
export const CSRF_HEADER = 'X-T125-CSRF';

interface FetchOptions {
  data?: any;
  method?: string;
  auth?: boolean;
}

export async function fetchData(url: string, options?: FetchOptions) {
  const { data, method = 'GET', auth = true } = options || {};
  const requestOptions: RequestInit = {
    method,
  };
  const headers: Record<string, string> = {};
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method.toUpperCase())) {
    headers[CSRF_HEADER] = '1';
  }
  if (data) {
    requestOptions.body = JSON.stringify(data);
  }
  requestOptions.headers = headers;
  if (auth && ADMIN_USERNAME) {
    headers.Authorization = `Basic ${ADMIN_USERNAME}`;
    requestOptions.mode = 'cors';
    requestOptions.credentials = 'include';
  }
  const response = await fetch(url, requestOptions);
  return response.text();
}

export async function getUnauthedData(url: string, options?: FetchOptions) {
  const opts = {
    method: 'GET',
    auth: false,
    ...options,
  };
  return fetchData(url, opts);
}

// The `??` fallback, no default: an absent method is undefined (GET).
export async function sendPlain(url: string, options?: { method?: string }) {
  const { method } = options ?? {};
  const init = { method };
  return fetch(url, init);
}
