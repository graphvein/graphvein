import axios from 'axios';

// HP-1: the path is a property of the argument, behind a text.
export async function send({ path, data, method = 'POST' }: { path: string; data?: unknown; method?: string }) {
  const address = `/api${path}`;
  return fetch(address, { method, body: JSON.stringify(data) });
}

// HP-1: a member of the argument, and a constant pattern of it.
export const read = async (args: { url: string }) => fetch(args.url);
export const load = async (options: { url: string; id?: string }) => {
  const { url } = options;
  return fetch(url);
};

// HP-1: an axios request built from the argument.
export const ask = ({ to, ...rest }: { to: string; method?: string }) => axios({ ...rest, url: to });

// HP-6: a whole address stays as it is, a path gets the prefix.
export async function authed(url: string, options: { method?: string } = {}) {
  const full = url.startsWith('http') ? url : `/api${url}`;
  return axios({ url: full, ...options });
}

// HP-4: one more function on the way.
export const save = (args: { path: string; data?: unknown }) => send(args);

// HP-7: the request runs only for some callers.
export async function maybe({ path, submit = false }: { path: string; submit?: boolean }) {
  if (!path) return undefined;
  if (submit) {
    return send({ path });
  }
  return undefined;
}
