const values = new Map<string, any>();

export const container = {
  set: (name: string, value: unknown) => void values.set(name, value),
  get: (name: string) => values.get(name),
};
