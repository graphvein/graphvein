const kept: Record<string, unknown> = {};
export function remember<T>(name: string, make: () => T): T {
  return (kept[name] ??= make()) as T;
}
