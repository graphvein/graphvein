import axios from 'axios';

export const get = (base: string) => (path: string) => fetch(path);
export const from = (base: string) => (path: string) => fetch(base + path);
export const under = (base: string) => (path: string) => fetch(`${base}/${path}`);
export const send = (method: string) => (path: string) => fetch(path, { method });
export const same = (path: string) => (path: string) => fetch(path);

export function open(base: string) {
  return (path: string) => fetch(`/api${path}`);
}
export function below(base: string) {
  return (path: string) => fetch(`${base}/${path}`);
}
export function build(base: string) {
  const root = base + '/api';
  return function (path: string) {
    return fetch(root + path);
  };
}
export function posting(base: string) {
  return (path: string, body: object) => axios.post(base + path, body);
}

export class Client {
  at(base: string) {
    return (path: string) => fetch(base + path);
  }
  to = (base: string) => (path: string) => fetch(path);
}

// The path is the outer function's own.
export const later = (path: string) => () => fetch(path);
export function laterToo(path: string) {
  return () => fetch(path);
}

// Not read.
export const kept = (base: string) => (path: string) => fetch(base + path);
export const deep = (base: string) => (version: string) => (path: string) => fetch(path);
export const waits = async (base: string) => (path: string) => fetch(path);
export function either(base: string) {
  if (!base) return (path: string) => fetch('/api' + path);
  return (path: string) => fetch(path);
}
export const written = (base: string) => (path: string) => {
  path = '/other' + path;
  return fetch(path);
};
// A second request beside the one that takes the path.
export const noted = (base: string) => (path: string) => {
  fetch('/items');
  return fetch(base + path);
};
export const spread = (base: string) => (path: string) => fetch(path);
