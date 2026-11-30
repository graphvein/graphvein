// Rows CP-2 and CP-3: fetch method normalisation and lower-case methods.
import axios from 'axios';
export function m1() { return fetch('/t081-items', { method: 'post' }); }
export function m2() { return fetch('/t081-items', { method: 'delete' }); }
export function m3() { return fetch('/t081-items', { method: 'patch' }); }
export function m4() { return fetch('/t081-items', { method: 'Patch' }); }
export function m5() { return fetch('/t081-any', { method: 'patch' }); }
export function m6() { return fetch('/t081-items', { method: 'PATCH' }); }
export function m7() { return fetch('/t081-any', { method: 'PROPFIND' }); }
export function m8() { return fetch('/t081-items', { method: 'connect' }); }
export function m9() { return fetch('/t081-items', { method: 'TRACE' }); }
export function m10() { return fetch('/t081-items', { method: 'GET ' }); }
export function m11() { return fetch('/t081-items', { method: '' }); }
export function m12() { return fetch('/t081-any', { method: null }); }
export function m13() { return axios.request({ url: '/t081-items', method: 'patch' }); }
// Row CP-3 (T093): an upper-case method outside Node's llhttp list.
export function m14() { return fetch('/t081-any', { method: 'FROB' }); }
export function m15() { return fetch('/t081-any', { method: 'QUERY' }); }
export function m16() { return fetch('/t081-any', { method: 'DESCRIBE' }); }
export function m17() { return fetch('/t081-any', { method: 'PRI' }); }
export function m18() { return fetch('/t081-any', { method: 'M-SEARCH' }); }
