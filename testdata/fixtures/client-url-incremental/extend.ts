// Row QM-4 (T093): after a query or fragment statement the serialization
// may end in `?...` or `#...`; appended text that does not start with `?`
// or `#` lands there, not in the path.
export function searchThenPath() { const u = new URL('/t087/items', location.origin); u.searchParams.set('a', '1'); return fetch(u.href + '/x'); }
export function hashThenPath() { const u = new URL('/t087/items', location.origin); u.hash = 'top'; return fetch(`${u.toString()}/x`); }
export function searchAssigned() { const u = new URL('/t087/items', location.origin); u.search = 'q'; return fetch(`${u.toString()}/x`); }
export function absoluteThenPath() { const u = new URL('http://localhost:4000/t087/items'); u.searchParams.append('a', '1'); return fetch(u.href + '/x'); }
export function queryThenAmpersand() { const u = new URL('/t087/items', location.origin); u.searchParams.set('a', '1'); return fetch(u.href + '&b=2'); }
export function queryThenFragment() { const u = new URL('/t087/items', location.origin); u.searchParams.set('a', '1'); return fetch(u.href + '#x'); }
export function queryThenEmpty() { const u = new URL('/t087/items', location.origin); u.searchParams.set('a', '1'); return fetch(u.href + ''); }
export function noStatement() { const u = new URL('/t087/items', location.origin); return fetch(u.href + '/x'); }
