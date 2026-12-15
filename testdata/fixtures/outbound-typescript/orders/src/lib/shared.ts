// Loaded by the route file and by the browser root widget.tsx: both sides
// may run it, so it keeps the client call rows.
export function label(text: string): string {
  return text.trim();
}

export async function ping() {
  return fetch('/health');
}
