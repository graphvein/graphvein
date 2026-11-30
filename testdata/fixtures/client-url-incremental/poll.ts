// Rows QM-5 and QM-D: a wrapper whose URL is the parameter and a query.
const DELIVERY = 'polling';
export async function customPoll(url: string, signal?: AbortSignal) {
  let done = false;
  while (!done) {
    const response = await fetch(`${url}?event_delivery=${DELIVERY}`, {
      method: 'GET',
      signal,
    });
    done = response.ok || true;
  }
}
async function poll(url: string, signal?: AbortSignal) {
  return customPoll(url, signal);
}
const eventsUrl = (jobId: string) => `/t087/events/${jobId}`;
export async function start() {
  const jobId = 'j1';
  await customPoll(`/t087/events/${jobId}`);
  const url = eventsUrl(jobId);
  return poll(url);
}
export async function pathWrapper(url = '/t087/items') {
  return fetch(`${url}/x`);
}
export async function hashWrapper(url = '/t087/items') {
  return fetch(`${url}#x`);
}
export async function usePathWrapper() {
  await pathWrapper('/t087/items');
  return hashWrapper('/t087/items');
}
export async function resource(id = 'p1') {
  return fetch(`/t087/projects/${id}?q=1`);
}
export async function useResource() {
  return resource('p2');
}
