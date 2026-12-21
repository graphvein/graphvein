// Row NE-R4: no page, route or middleware imports this file.
export function unbuilt() {
  return fetch(`${process.env.NEXT_PUBLIC_API_HOST}api/admin/status`);
}
