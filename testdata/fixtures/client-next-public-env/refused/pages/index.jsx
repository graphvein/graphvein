// Row NE-R1: the config's env key may define the value.
export function load() {
  return fetch(`${process.env.NEXT_PUBLIC_API_HOST}api/admin/status`);
}
export default function Page() { return null; }
