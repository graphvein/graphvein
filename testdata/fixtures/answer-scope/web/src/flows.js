export function loadFlow() {
  return fetch('/flows/7');
}

export function removeFlow() {
  return fetch('/flows/7', { method: 'DELETE' });
}
