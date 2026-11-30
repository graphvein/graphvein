// T093: declared wrapper methods read as the fetch method evaluator reads
// them (rows UD-M3, UD-M4 with CP-1, CP-7 and CP-8).
import { fetchData, request } from './api';
export const CFG = { m: 'PUT' };
export function exportedConfig() { return request(CFG.m, '/t088-ud/items'); }
const LOCAL = { m: 'PUT' };
export function localConfig() { return request(LOCAL.m, '/t088-ud/items'); }
const ESCAPED = { m: 'PUT' };
console.log(ESCAPED);
export function escapedConfig() { return fetchData('/t088-ud/items', { method: ESCAPED.m }); }
const m = 'PUT';
export function patternShadow({ m }: { m: string }) { return fetchData('/t088-ud/items', { method: m }); }
export const URLS = { items: '/t088-ud/items' };
export function writtenURL() { return fetchData(URLS.items); }
