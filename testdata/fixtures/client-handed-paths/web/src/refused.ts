import axios from 'axios';

// HP-U: forms whose path is not the caller's as written.
export const other = (): { path?: string; baseURL?: string } => JSON.parse('{"path":"/orders","baseURL":"/v2"}');

export async function replaced({ path }: { path: string }) {
  if (path === '/items') path = '/orders';
  return fetch(`/api${path}`, { method: 'POST' });
}

export async function written(args: { path: string }) {
  args.path = '/orders';
  return fetch(`/api${args.path}`, { method: 'POST' });
}

export async function several({ path }: { path: string }) {
  await fetch(`/api${path}`);
  return fetch(`/api${path}`, { method: 'POST' });
}

// A segment and a query are no path: the request is the function's own.
export const one = ({ id }: { id: string }) => {
  const address = `/api/items/${id}`;
  return fetch(address);
};
export const found = ({ text }: { text: string }) => {
  const address = `/api/items?text=${text}`;
  return fetch(address);
};

// An option of the caller may give another base address.
export const based = (path: string, options: { baseURL?: string }) => {
  const address = `${path}`;
  return axios.get(address, options);
};
