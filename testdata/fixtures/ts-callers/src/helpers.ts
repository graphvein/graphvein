export function helper(): number {
  return 1;
}

export function wrap<T>(fn: T): T {
  return fn;
}

export function mark(name: string): (...args: unknown[]) => void {
  return () => void name;
}
