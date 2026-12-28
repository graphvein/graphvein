export function origin(value?: string, session?: string) {
  if (value) return value;
  return session ? "https://example.com" : "http://127.0.0.1";
}
