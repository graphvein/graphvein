// Row FI-4: wrappers keep the object-literal requirement.
function send(path: string, options?: RequestInit) { return fetch(path, { ...options }); }
const options = { method: 'PUT' };
export function viaWrapper() { return send('/t085-items', options); }
export function viaWrapperLiteral() { return send('/t085-items', { method: 'DELETE' }); }
function removeAt(path: string) { const options = { method: 'DELETE' }; return fetch(path, options); }
export function viaLocal() { return removeAt('/t085-items'); }
