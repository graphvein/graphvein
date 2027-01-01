export function load() {
  return fetch(`${process.env.NEXT_PUBLIC_BASE_PATH}/api/health`);
}
