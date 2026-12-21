// Example: archive a flow (an endpoint the API does not serve: the call
// is unmatched, and production scope leaves it out as a documentation
// example).
export function archiveFlow() {
  return fetch('/flows/42/archive', { method: 'POST' });
}
