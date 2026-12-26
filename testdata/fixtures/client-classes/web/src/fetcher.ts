export async function fetcher<T>(input: RequestInfo, init?: RequestInit): Promise<T> {
  const res = await fetch(input, init);
  return res.json();
}

export async function merge(input: RequestInfo, init?: RequestInit) {
  const res = await fetch(input, { ...init, ...(init?.headers && { headers: init.headers }) });
  return res.json();
}

export const send = (url: string) => fetch(url, { method: 'POST' });
