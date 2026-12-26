export const entityUrl = (url, ...ids) => [url, ...ids.map((id) => encodeURIComponent(id))].join('/');
export const segments = (...parts) => ['/api', ...parts].join('/');
export const compacted = (url, ...ids) => [url, ...ids.filter(Boolean)].join('/');
