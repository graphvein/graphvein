export function items(id: string) {
  fetch(`/api/hrm/items/${id}`);
  fetch('/api/hrm/items', {method: 'POST'});
  fetch(`${import.meta.env.VITE_HRM_API}/hrm/status`);
  fetch(`${import.meta.env.VITE_HRM_API}/hrm/items/${id}`);
}

// send forwards its first argument: the client-wrapper question.
export function send(path: string) {
  return fetch(path);
}

export function viaSend(id: string) {
  send(`/api/hrm/items/${id}`);
  send('/api/hrm/status');
}

import { fetchData } from './api';
import { itemPath, statusPath } from '@hrm/paths';

export async function viaFetchData(id: string) {
  await fetchData(itemPath(id));
  await fetchData(statusPath, { method: 'GET' });
}
