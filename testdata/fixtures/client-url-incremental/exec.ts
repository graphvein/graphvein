// The executable helper reading (T093): a written parameter, a reassigned
// helper binding and a body that can end without a return refuse it.
function plain(p: string) { return `${p}/x`; }
export function usePlain() { return fetch(plain('/t087/items')); }
function reassigned(p: string) { return `${p}/x`; }
export function reassign() { reassigned = (p: string) => p; }
export function useReassigned() { return fetch(reassigned('/t087/items')); }
function defaultWrite(p: string, q = (() => { p = '/t087/users'; })()) { return `${p}/x`; }
export function useDefaultWrite() { return fetch(defaultWrite('/t087/items')); }
function fallsThrough(p: string) { if (p) { return `${p}/x`; } }
export function useFallsThrough() { return fetch(fallsThrough('/t087/items')); }
function bothBranches(p: string) { if (p) { return `${p}/x`; } else { return '/t087/users'; } }
export function useBothBranches() { return fetch(bothBranches('/t087/items')); }
export function live(p: string) { return `${p}/x`; }
export function setLive() { live = (p: string) => p; }
