// Row QM-D: a file that binds `window`.
const window = { location: { origin: 'http://other.example' } };
export function shadowedWindow() {
  const u = new URL('/t087/items', window.location.origin);
  return fetch(u.href);
}
