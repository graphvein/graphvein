// Row CP-7 (T093): JavaScript parameter patterns (a default's left side,
// a rest parameter, a destructured component prop).
const O = { method: 'PUT' };
export function defaulted(O = {}) { return fetch('/t081-items', O); }
const url = '/t081-items';
export function defaultedURL(url = '/t081-url/a') { return fetch(url); }
export function rest(...O) { return fetch('/t081-items', O); }
const method = 'PUT';
export function Component({ method }) { return fetch('/t081-items', { method }); }
export function outer() { return fetch(url, O); }
